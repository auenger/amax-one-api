package controller

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yzw/aihub/common"
	"github.com/yzw/aihub/common/backoff"
	"github.com/yzw/aihub/common/config"
	"github.com/yzw/aihub/common/ctxkey"
	"github.com/yzw/aihub/common/helper"
	"github.com/yzw/aihub/common/logger"
	"github.com/yzw/aihub/middleware"
	dbmodel "github.com/yzw/aihub/model"
	"github.com/yzw/aihub/monitor"
	"github.com/yzw/aihub/relay/controller"
	"github.com/yzw/aihub/relay/meta"
	"github.com/yzw/aihub/relay/model"
	"github.com/yzw/aihub/relay/relaymode"
)

// https://platform.openai.com/docs/api-reference/chat

func relayHelper(c *gin.Context, relayMode int) *model.ErrorWithStatusCode {
	var err *model.ErrorWithStatusCode
	switch relayMode {
	case relaymode.ImagesGenerations:
		err = controller.RelayImageHelper(c, relayMode)
	case relaymode.AudioSpeech:
		fallthrough
	case relaymode.AudioTranslation:
		fallthrough
	case relaymode.AudioTranscription:
		err = controller.RelayAudioHelper(c, relayMode)
	case relaymode.Proxy:
		err = controller.RelayProxyHelper(c, relayMode)
	default:
		err = controller.RelayTextHelper(c)
	}
	return err
}

// shouldSameChannelRetry reports whether an error is "transient upstream
// pressure that may recover if we just wait" — worth retrying on the SAME
// channel with backoff instead of immediately failing over to a new one.
//
// 429 (rate limit) is the primary case: the limit window will pass. Timeouts
// (408/503/504) are also transient. Persistent 5xx (500/502...) and other 4xx
// fall through to the existing channel-failover behavior (shouldRetry) instead.
func shouldSameChannelRetry(statusCode int) bool {
	switch statusCode {
	case http.StatusTooManyRequests: // 429
		return true
	case http.StatusRequestTimeout: // 408
		return true
	case http.StatusServiceUnavailable: // 503
		return true
	case http.StatusGatewayTimeout: // 504
		return true
	}
	return false
}

// relayWithSameChannelRetry runs relayHelper on the currently-selected channel
// and, on a transient retryable error (429/timeout), retries on the SAME
// channel with exponential backoff + jitter before giving up.
//
// Two-tier retry: this is the "same-channel backoff" tier. When it exhausts,
// the caller (Relay) falls over to the existing RETRY_TIMES channel-failover
// loop, which picks a different channel and runs this same-channel backoff
// again on the new channel.
//
// Guards:
//   - Streaming boundary: once the response body has started being written
//     (c.Writer.Written()), retry is impossible — return the last error.
//   - Client disconnect: backoff sleep is cancelable via request context.
//   - Total budget: cumulative backoff wait is capped by RetryBackoffTotalLimit.
func relayWithSameChannelRetry(c *gin.Context, relayMode int) *model.ErrorWithStatusCode {
	ctx := c.Request.Context()
	bizErr := relayHelper(c, relayMode)
	if bizErr == nil {
		return nil
	}
	// Streaming boundary: if the adaptor already started writing the response
	// body (e.g. an SSE stream that broke mid-way), retry is impossible.
	if c.Writer.Written() {
		return bizErr
	}
	if !config.RetryBackoffEnabled {
		return bizErr
	}
	if !shouldSameChannelRetry(bizErr.StatusCode) {
		return bizErr
	}
	// Hard rate limit short-circuit: some 429s come from minute-level (or longer)
	// upstream windows where retrying the SAME channel 1-4s later is guaranteed
	// to fail and only amplifies upstream pressure (1 client request → 4 upstream
	// requests inside the same window). For these, skip same-channel backoff and
	// let the outer Relay loop fail over to a different channel instead.
	//
	// Examples covered: GLM 1302 (per-minute RPM hard limit), GLM 1308 (quota
	// window exhausted), Anthropic-format rate_limit_error (long-window).
	if isHardRateLimit(&bizErr.Error) {
		logger.Infof(ctx, "same-channel backoff: channel #%d hard rate limit (code=%v type=%s), skip backoff, defer to cross-channel failover",
			c.GetInt(ctxkey.ChannelId), bizErr.Error.Code, bizErr.Error.Type)
		return bizErr
	}

	channelId := c.GetInt(ctxkey.ChannelId)
	times := config.RetryBackoffTimes
	if times < 0 {
		times = 0
	}
	budget := time.Duration(config.RetryBackoffTotalLimit) * time.Second
	backoffStart := time.Now()

	for attempt := 1; attempt <= times; attempt++ {
		// Total-budget guard (Scenario 8): stop once the same-channel backoff
		// budget is exhausted, so a request never blocks indefinitely.
		if budget > 0 && time.Since(backoffStart) >= budget {
			logger.Infof(ctx, "same-channel backoff: channel #%d budget %v exhausted after %d attempt(s), stop",
				channelId, budget, attempt-1)
			break
		}
		delay := backoff.Delay(attempt, config.RetryBackoffBaseDelay, config.RetryBackoffMaxDelay, config.RetryBackoffJitter)
		// Clamp the final delay to the remaining budget so we never overshoot.
		if budget > 0 {
			remaining := budget - time.Since(backoffStart)
			if delay > remaining {
				delay = remaining
			}
			if delay <= 0 {
				break
			}
		}
		logger.Infof(ctx, "same-channel backoff: channel #%d retry %d/%d after %v (last status=%d: %s)",
			channelId, attempt, times, delay, bizErr.StatusCode, bizErr.Error.Message)
		// Cancelable sleep: abort immediately on client disconnect.
		select {
		case <-ctx.Done():
			logger.Infof(ctx, "same-channel backoff: client disconnected on channel #%d, abort", channelId)
			return bizErr
		case <-time.After(delay):
		}
		// Reset request body for re-send (consumed by the previous relayHelper).
		requestBody, _ := common.GetRequestBody(c)
		c.Request.Body = io.NopCloser(bytes.NewBuffer(requestBody))
		bizErr = relayHelper(c, relayMode)
		if bizErr == nil {
			logger.Infof(ctx, "same-channel backoff: channel #%d succeeded on attempt %d/%d",
				channelId, attempt, times)
			return nil
		}
		// If the body has started writing, no further retry is possible.
		if c.Writer.Written() {
			logger.Infof(ctx, "same-channel backoff: channel #%d response started writing, stop retrying", channelId)
			break
		}
		// If the new error is no longer same-channel-retryable, stop backoff.
		if !shouldSameChannelRetry(bizErr.StatusCode) {
			logger.Infof(ctx, "same-channel backoff: channel #%d error changed to status=%d, stop backoff",
				channelId, bizErr.StatusCode)
			break
		}
	}
	return bizErr
}

// recordTiming captures t_response and asynchronously writes the full timing record.
func recordTiming(c *gin.Context) {
	tRequest, _ := c.Get(ctxkey.TimingTRequest)
	tRelay, _ := c.Get(meta.TimingTRelay)
	tUpstream, _ := c.Get("timing_t_upstream")
	tBodyDone, _ := c.Get(ctxkey.TimingTBodyDone)
	tResponse := time.Now().UnixMilli()

	tReqMs, _ := tRequest.(int64)
	tRelayMs, _ := tRelay.(int64)
	tUpMs, _ := tUpstream.(int64)
	tBdMs, _ := tBodyDone.(int64)

	// Only record if we have the initial timestamp
	if tReqMs == 0 {
		return
	}

	channelId := c.GetInt(ctxkey.ChannelId)
	channelName := c.GetString(ctxkey.ChannelName)
	userId := c.GetInt(ctxkey.Id)
	username := c.GetString(ctxkey.Username)
	if username == "" && userId > 0 {
		username = dbmodel.GetUsernameById(userId)
	}
	tokenName := c.GetString(ctxkey.TokenName)
	modelName := c.GetString(ctxkey.OriginalModel)
	requestId := c.GetString(helper.RequestIdKey)

	// Determine is_stream from request body
	isStream := false
	if _, err := common.GetRequestBody(c); err == nil {
		var req struct {
			Stream bool `json:"stream"`
		}
		_ = common.UnmarshalBodyReusable(c, &req)
		isStream = req.Stream
	}

	middlewareMs := tRelayMs - tReqMs
	upstreamMs := tUpMs - tRelayMs

	var streamMs, responseMs int64
	if tBdMs > 0 {
		streamMs = tBdMs - tUpMs
		responseMs = tResponse - tBdMs
	} else {
		responseMs = tResponse - tUpMs
	}
	totalMs := tResponse - tReqMs

	// Clamp negative values to 0 (can happen if hooks weren't reached)
	if middlewareMs < 0 {
		middlewareMs = 0
	}
	if upstreamMs < 0 {
		upstreamMs = 0
	}
	if streamMs < 0 {
		streamMs = 0
	}
	if responseMs < 0 {
		responseMs = 0
	}
	if totalMs < 0 {
		totalMs = 0
	}

	timing := &dbmodel.RequestTiming{
		RequestId:    requestId,
		ChannelId:    channelId,
		ChannelName:  channelName,
		UserId:       c.GetInt(ctxkey.Id),
		Username:     username,
		TokenName:    tokenName,
		ModelName:    modelName,
		IsStream:     isStream,
		TRequest:     tReqMs,
		TRelay:       tRelayMs,
		TUpstream:    tUpMs,
		TBodyDone:    tBdMs,
		TResponse:    tResponse,
		MiddlewareMs: middlewareMs,
		UpstreamMs:   upstreamMs,
		StreamMs:     streamMs,
		ResponseMs:   responseMs,
		TotalMs:      totalMs,
	}
	dbmodel.RecordTimingAsync(c.Request.Context(), timing)

	// Update Log.ProxyMs for the corresponding request
	if requestId != "" && middlewareMs >= 0 {
		dbmodel.UpdateLogProxyMs(c.Request.Context(), requestId, middlewareMs)
	}
}

func Relay(c *gin.Context) {
	ctx := c.Request.Context()
	relayMode := relaymode.GetByPath(c.Request.URL.Path)
	if config.DebugEnabled {
		requestBody, _ := common.GetRequestBody(c)
		logger.Debugf(ctx, "request body: %s", string(requestBody))
	}
	channelId := c.GetInt(ctxkey.ChannelId)
	userId := c.GetInt(ctxkey.Id)
	originalModel := c.GetString(ctxkey.OriginalModel)

	// Track concurrency: increment on entry, decrement on exit
	monitor.IncrConcurrency(channelId, originalModel)
	defer monitor.DecrConcurrency(channelId, originalModel)

	startTime := time.Now()
	bizErr := relayWithSameChannelRetry(c, relayMode)
	latencyMs := time.Since(startTime).Milliseconds()
	// Record timing for every relay attempt
	recordTiming(c)
	if bizErr == nil {
		monitor.Emit(channelId, true)
		// Record metrics for smart load balancing
		monitor.RecordMetrics(channelId, latencyMs, true, 0)
		return
	}
	lastFailedChannelId := channelId
	channelName := c.GetString(ctxkey.ChannelName)
	group := c.GetString(ctxkey.Group)
	go processChannelRelayError(ctx, userId, channelId, channelName, *bizErr)
	// Record metrics for smart load balancing (failure)
	monitor.RecordMetrics(channelId, latencyMs, false, 0)
	requestId := c.GetString(helper.RequestIdKey)
	retryTimes := config.RetryTimes
	if !shouldRetry(c, bizErr.StatusCode) {
		logger.Errorf(ctx, "relay error happen, status code is %d, won't retry in this case", bizErr.StatusCode)
		retryTimes = 0
	}
	// Hard rate limits (GLM 1302/1308, Anthropic rate_limit_error) represent a
	// per-channel upstream window limit. Each channel has an INDEPENDENT upstream
	// quota, so failing over to another channel is the correct response — even
	// when the operator hasn't configured RetryTimes. Without this, a single
	// rate-limited channel returns 429 to the client while healthy alternatives
	// sit idle. Force enough attempts to cover a small channel pool; the loop's
	// ShouldFailover/lastFailedChannelId skips avoid retrying the bad channel.
	if retryTimes == 0 && isHardRateLimit(&bizErr.Error) {
		retryTimes = 3
		logger.Infof(ctx, "hard rate limit on channel #%d (code=%v), forcing cross-channel failover (3 attempts, RetryTimes=0)",
			channelId, bizErr.Error.Code)
	}
	for i := retryTimes; i > 0; i-- {
		channel, err := dbmodel.CacheGetRandomSatisfiedChannel(group, originalModel, i != retryTimes)
		if err != nil {
			logger.Errorf(ctx, "CacheGetRandomSatisfiedChannel failed: %+v", err)
			break
		}
		// Skip unhealthy channels during retry
		if common.RedisEnabled && monitor.ShouldFailover(channel.Id) {
			logger.Infof(ctx, "health: skipping unhealthy channel #%d during retry (remain times %d)", channel.Id, i)
			continue
		}
		logger.Infof(ctx, "using channel #%d to retry (remain times %d)", channel.Id, i)
		if channel.Id == lastFailedChannelId {
			continue
		}
		middleware.SetupContextForSelectedChannel(c, channel, originalModel)
		// Update request model for retry channel (may have different downgrade config)
		retryRequestModel := originalModel
		if channel.DowngradeThresholdPct > 0 {
			if downgradedModel := monitor.CheckDowngradeForChannel(channel.Id); downgradedModel != "" {
				retryRequestModel = downgradedModel
			}
		}
		c.Set(ctxkey.RequestModel, retryRequestModel)
		// Streaming boundary: once the response body started writing (e.g. a
		// mid-stream upstream break), failover to another channel is impossible
		// — bail out with the last error rather than corrupting the response.
		if c.Writer.Written() {
			logger.Infof(ctx, "relay: response body already written, cannot failover to channel #%d", channel.Id)
			break
		}
		requestBody, err := common.GetRequestBody(c)
		c.Request.Body = io.NopCloser(bytes.NewBuffer(requestBody))
		// Track concurrency for retry channel
		monitor.IncrConcurrency(channel.Id, originalModel)
		bizErr = relayWithSameChannelRetry(c, relayMode)
		monitor.DecrConcurrency(channel.Id, originalModel)
		if bizErr == nil {
			// Record new affinity mapping for the successful retry channel
			if affinityErr := middleware.RecordAffinityMapping(c, channel.Id); affinityErr != nil {
				logger.Errorf(ctx, "affinity: failed to record mapping after retry: %s", affinityErr.Error())
			}
			if affinityErr := middleware.RecordSessionFallbackMapping(c, channel.Id); affinityErr != nil {
				logger.Errorf(ctx, "affinity: failed to record session mapping after retry: %s", affinityErr.Error())
			}
			return
		}
		channelId := c.GetInt(ctxkey.ChannelId)
		lastFailedChannelId = channelId
		channelName := c.GetString(ctxkey.ChannelName)
		go processChannelRelayError(ctx, userId, channelId, channelName, *bizErr)
	}
	if bizErr != nil {
		if bizErr.StatusCode == http.StatusTooManyRequests {
			bizErr.Error.Message = "当前分组上游负载已饱和，请稍后再试 | upstream: " + bizErr.Error.Message
		}

		// BUG: bizErr is in race condition
		bizErr.Error.Message = helper.MessageWithRequestId(bizErr.Error.Message, requestId)
		c.JSON(bizErr.StatusCode, gin.H{
			"error": bizErr.Error,
		})
	}
}

func shouldRetry(c *gin.Context, statusCode int) bool {
	if _, ok := c.Get(ctxkey.SpecificChannelId); ok {
		// If this was an affinity-bound channel, allow retry by clearing the binding.
		// The affinity middleware already validated the channel, so a failure here
		// means the channel went down between validation and actual use.
		if _, hasAffinity := c.Get(ctxkey.ConversationId); hasAffinity {
			// Clear affinity so retry can pick a different channel
			middleware.ClearAffinityMapping(c)
			c.Set(ctxkey.SpecificChannelId, "") // Clear to allow random selection in retry
			c.Set(ctxkey.OriginalModel, c.GetString(ctxkey.RequestModel))
			logger.Infof(c.Request.Context(), "affinity: bound channel failed, clearing mapping and allowing retry")
		} else if _, hasFallback := c.Get(ctxkey.SessionFallbackId); hasFallback {
			middleware.ClearAffinityMapping(c)
			c.Set(ctxkey.SpecificChannelId, "")
			c.Set(ctxkey.OriginalModel, c.GetString(ctxkey.RequestModel))
			logger.Infof(c.Request.Context(), "affinity: bound channel failed (session fallback), clearing mapping and allowing retry")
		} else {
			return false // Explicit channel selection (e.g., sk-xxx-channelId), no retry
		}
	}
	if statusCode == http.StatusTooManyRequests {
		return true
	}
	if statusCode/100 == 5 {
		return true
	}
	if statusCode == http.StatusBadRequest {
		return false
	}
	if statusCode/100 == 2 {
		return false
	}
	return true
}

func processChannelRelayError(ctx context.Context, userId int, channelId int, channelName string, err model.ErrorWithStatusCode) {
	logger.Errorf(ctx, "relay error (channel id %d, user id: %d): %s", channelId, userId, err.Message)
	// https://platform.openai.com/docs/guides/error-codes/api-errors
	if monitor.ShouldDisableChannel(&err.Error, err.StatusCode) {
		monitor.DisableChannel(channelId, channelName, err.Message)
	} else {
		monitor.Emit(channelId, false)
	}
	// Health-aware: distinguish quota-exhaustion 429 from transient rate limits
	if err.StatusCode == http.StatusTooManyRequests {
		if isQuotaExhaustedRateLimit(&err.Error) {
			reason, ttl := parseRateLimitExhaustion(&err.Error)
			monitor.MarkChannelRateLimitExhausted(channelId, reason, ttl)
		} else {
			monitor.MarkChannelDegraded(channelId, "rate limited (429)")
		}
	}
}

// isQuotaExhaustedRateLimit detects whether a 429 error indicates quota exhaustion
// (long-window limit) vs. a transient per-second/per-minute rate limit.
// isHardRateLimit reports whether a 429 represents an upstream window/quota
// hard limit where retrying the SAME channel within seconds is guaranteed to
// fail (and only worsens the limit). Used by relayWithSameChannelRetry to
// short-circuit useless backoff and defer to cross-channel failover.
//
// This is intentionally a SUPERSET of isQuotaExhaustedRateLimit:
//   - 1302 is NOT quota-exhausted (the window passes in ~1 minute) but IS
//     useless to retry within the same window — so it returns true here.
//   - 1308 is quota-exhausted (long window) — true here AND in isQuotaExhausted.
//   - Generic Anthropic-format rate_limit_error — true in both.
func isHardRateLimit(err *model.Error) bool {
	codeStr := fmt.Sprint(err.Code)
	// GLM-specific codes are authoritative regardless of how the error body
	// was wrapped (OpenAI vs Anthropic format).
	if codeStr == "1302" || codeStr == "1308" {
		return true
	}
	// Anthropic-format rate_limit_error type means the upstream is enforcing a
	// real window limit (e.g. tokens/minute), not a transient blip.
	if err.Type == "rate_limit_error" {
		return true
	}
	// Generic exhaustion keywords from Chinese upstream error messages.
	msg := err.Message
	if strings.Contains(msg, "使用上限") || strings.Contains(msg, "100%") {
		return true
	}
	return false
}

func isQuotaExhaustedRateLimit(err *model.Error) bool {
	msg := err.Message
	codeStr := fmt.Sprint(err.Code)

	// GLM-specific codes are authoritative when present. GLM emits them even when
	// the error body is wrapped in Anthropic format (type=rate_limit_error), so the
	// code must be checked before the type-based heuristic below.
	//   1308 = quota window exhausted (long-window) → treat as exhausted
	//   1302 = transient per-second/per-minute rate limit → NOT exhausted
	if codeStr == "1308" {
		return true
	}
	if codeStr == "1302" {
		return false
	}
	// Anthropic-format rate_limit_error type indicates quota exhaustion
	if err.Type == "rate_limit_error" {
		return true
	}
	// Generic: message contains exhaustion keywords
	if strings.Contains(msg, "使用上限") || strings.Contains(msg, "100%") {
		return true
	}
	return false
}

var resetTimePattern = regexp.MustCompile(`(\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2})\s*重置`)

// parseRateLimitExhaustion extracts a reason and TTL from the error message.
// Falls back to a 30-minute TTL if no reset time can be parsed.
func parseRateLimitExhaustion(err *model.Error) (string, time.Duration) {
	msg := err.Message
	codeStr := fmt.Sprint(err.Code)

	reason := "rate_limit quota exhausted"
	if codeStr != "" {
		reason = fmt.Sprintf("rate_limit quota exhausted (code: %s)", codeStr)
	}

	matches := resetTimePattern.FindStringSubmatch(msg)
	if len(matches) >= 2 {
		resetTime, err := time.ParseInLocation("2006-01-02 15:04:05", matches[1], time.Local)
		if err == nil {
			ttl := time.Until(resetTime)
			if ttl > 0 {
				return reason, ttl
			}
		}
	}

	return reason, 30 * time.Minute
}

func RelayNotImplemented(c *gin.Context) {
	err := model.Error{
		Message: "API not implemented",
		Type:    "aihub_error",
		Param:   "",
		Code:    "api_not_implemented",
	}
	c.JSON(http.StatusNotImplemented, gin.H{
		"error": err,
	})
}

func RelayNotFound(c *gin.Context) {
	err := model.Error{
		Message: fmt.Sprintf("Invalid URL (%s %s)", c.Request.Method, c.Request.URL.Path),
		Type:    "invalid_request_error",
		Param:   "",
		Code:    "",
	}
	c.JSON(http.StatusNotFound, gin.H{
		"error": err,
	})
}
