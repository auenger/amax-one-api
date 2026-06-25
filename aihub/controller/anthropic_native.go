package controller

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yzw/aihub/common/ctxkey"
	"github.com/yzw/aihub/common/helper"
	"github.com/yzw/aihub/monitor"
	"github.com/yzw/aihub/relay/controller"
	"github.com/yzw/aihub/service"
)

// relayAnthropicNativeOrFallback is the entry from RelayAnthropic when the
// selected channel is an Anthropic-protocol upstream. It wraps the single
// native passthrough attempt (delegated to relay/controller) with concurrency
// tracking, timing, metrics and Claude-format error rendering, mirroring what
// the convert path does. Minimal-verification scope: single attempt — cross-
// channel failover is not wired in yet; add it once 1302 is confirmed gone.
func relayAnthropicNativeOrFallback(c *gin.Context, claudeReq *service.ClaudeMessagesRequest) {
	ctx := c.Request.Context()
	channelId := c.GetInt(ctxkey.ChannelId)
	userId := c.GetInt(ctxkey.Id)
	channelName := c.GetString(ctxkey.ChannelName)
	originalModel := c.GetString(ctxkey.OriginalModel)

	monitor.IncrConcurrency(channelId, originalModel)
	defer monitor.DecrConcurrency(channelId, originalModel)

	startTime := time.Now()
	bizErr := controller.RelayAnthropicNativeHelper(c, claudeReq.Model, claudeReq.Stream, claudeReq.MaxTokens)
	latencyMs := time.Since(startTime).Milliseconds()

	if bizErr != nil {
		go processChannelRelayError(ctx, userId, channelId, channelName, *bizErr)
		monitor.RecordMetrics(channelId, latencyMs, false, 0)
		requestId := c.GetString(helper.RequestIdKey)
		bizErr.Error.Message = helper.MessageWithRequestId(bizErr.Error.Message, requestId)
		c.JSON(bizErr.StatusCode, gin.H{
			"type": "error",
			"error": gin.H{
				"type":    bizErr.Error.Type,
				"message": bizErr.Error.Message,
			},
			"upstream_code":   bizErr.Error.Code,
			"upstream_status": bizErr.StatusCode,
		})
		return
	}

	recordTiming(c)
	monitor.Emit(channelId, true)
	monitor.RecordMetrics(channelId, latencyMs, true, 0)
}
