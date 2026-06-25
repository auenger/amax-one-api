package controller

import (
	"bytes"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yzw/aihub/common"
	"github.com/yzw/aihub/common/ctxkey"
	"github.com/yzw/aihub/common/logger"
	"github.com/yzw/aihub/relay"
	"github.com/yzw/aihub/relay/adaptor/anthropic"
	"github.com/yzw/aihub/relay/adaptor/openai"
	"github.com/yzw/aihub/relay/billing"
	billingratio "github.com/yzw/aihub/relay/billing/ratio"
	"github.com/yzw/aihub/relay/meta"
	"github.com/yzw/aihub/relay/model"
)

// RelayAnthropicNativeHelper forwards the client's original Claude Messages
// request body to an Anthropic-protocol upstream VERBATIM (no
// Claude→OpenAI→Claude conversion) and writes the upstream response back
// verbatim, while keeping the standard billing/logging pipeline.
//
// Why this exists: the convert path double-converts the body, dropping
// cache_control / thinking blocks and flattening the structured system prompt.
// Upstreams (notably Zhipu's anthropic-compatible endpoint) fingerprint that
// mangled body as non-native traffic and return 1302 rate limits even though a
// direct Claude Code connection works fine. Sending the original bytes makes
// the proxied request indistinguishable from a direct one.
//
// The body's model field is intentionally NOT rewritten — byte fidelity is the
// whole point. Model mapping is used only for billing; operators who need
// upstream model renaming should use the non-passthrough (convert) path.
//
// modelName/stream/maxTokens are passed in (instead of re-parsing) because the
// caller (aihub/controller.RelayAnthropic) already parsed the Claude request.
// The original body must already be cached on the context (via
// common.UnmarshalBodyReusable) before calling this.
//
// Returns nil on success (response already written to c.Writer). On failure
// returns the error; the caller renders it as a Claude-format error.
func RelayAnthropicNativeHelper(c *gin.Context, modelName string, stream bool, maxTokens int) *model.ErrorWithStatusCode {
	ctx := c.Request.Context()
	meta := meta.GetByContext(c)
	meta.IsStream = stream

	// Billing model name (body is left untouched for byte fidelity).
	meta.OriginModelName = modelName
	billingModel := modelName
	if mapped, ok := getMappedModelName(modelName, meta.ModelMapping); ok {
		billingModel = mapped
	}
	if ctxModel := c.GetString(ctxkey.RequestModel); ctxModel != "" && ctxModel != modelName {
		billingModel = ctxModel
	}
	meta.ActualModelName = billingModel

	modelRatio := billingratio.GetModelRatio(billingModel, meta.ChannelType)
	groupRatio := billingratio.GetGroupRatio(meta.Group)
	ratio := modelRatio * groupRatio

	// Pre-consume quota. No OpenAI tokenizer here; estimate prompt tokens from
	// the raw body length. Actual billing settles on upstream-reported usage.
	rawBody, err := common.GetRequestBody(c)
	if err != nil {
		return openai.ErrorWrapper(err, "get_request_body_failed", http.StatusInternalServerError)
	}
	estPromptTokens := len(rawBody) / 4
	meta.PromptTokens = estPromptTokens
	fakeReq := &model.GeneralOpenAIRequest{Model: billingModel, MaxTokens: maxTokens}
	preConsumedQuota, bizErr := preConsumeQuota(ctx, fakeReq, estPromptTokens, ratio, meta)
	if bizErr != nil {
		logger.Warnf(ctx, "preConsumeQuota failed: %+v", *bizErr)
		return bizErr
	}

	adaptor := relay.GetAdaptor(meta.APIType)
	if adaptor == nil {
		billing.ReturnPreConsumedQuota(ctx, preConsumedQuota, meta.TokenId)
		return openai.ErrorWrapper(nil, "invalid_api_type", http.StatusBadRequest)
	}
	adaptor.Init(meta)

	// Send the ORIGINAL Claude body verbatim — the core of passthrough.
	resp, err := adaptor.DoRequest(c, meta, bytes.NewReader(rawBody))
	if err != nil {
		logger.Errorf(ctx, "DoRequest failed: %s", err.Error())
		billing.ReturnPreConsumedQuota(ctx, preConsumedQuota, meta.TokenId)
		return openai.ErrorWrapper(err, "do_request_failed", http.StatusInternalServerError)
	}
	if isErrorHappened(meta, resp) {
		billing.ReturnPreConsumedQuota(ctx, preConsumedQuota, meta.TokenId)
		return RelayErrorHandler(resp)
	}

	// Write the upstream response back verbatim and extract real usage.
	var usage *model.Usage
	var respErr *model.ErrorWithStatusCode
	if meta.IsStream {
		respErr, usage = anthropic.PassthroughStreamHandler(c, resp)
	} else {
		respErr, usage = anthropic.PassthroughHandler(c, resp)
	}
	c.Set(ctxkey.TimingTBodyDone, time.Now().UnixMilli())
	if respErr != nil {
		logger.Errorf(ctx, "passthrough response error: %+v", respErr)
		billing.ReturnPreConsumedQuota(ctx, preConsumedQuota, meta.TokenId)
		return respErr
	}

	go postConsumeQuota(ctx, usage, meta, fakeReq, ratio, preConsumedQuota, modelRatio, groupRatio, false)
	return nil
}
