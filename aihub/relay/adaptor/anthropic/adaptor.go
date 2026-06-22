package anthropic

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/yzw/aihub/relay/adaptor"
	"github.com/yzw/aihub/relay/meta"
	"github.com/yzw/aihub/relay/model"
)

type Adaptor struct {
}

func (a *Adaptor) Init(meta *meta.Meta) {

}

func (a *Adaptor) GetRequestURL(meta *meta.Meta) (string, error) {
	return fmt.Sprintf("%s/v1/messages", meta.BaseURL), nil
}

func (a *Adaptor) SetupRequestHeader(c *gin.Context, req *http.Request, meta *meta.Meta) error {
	adaptor.SetupCommonRequestHeader(c, req, meta)
	req.Header.Set("x-api-key", meta.APIKey)

	// Forward anthropic-version from client (or default).
	anthropicVersion := c.Request.Header.Get("anthropic-version")
	if anthropicVersion == "" {
		anthropicVersion = "2023-06-01"
	}
	req.Header.Set("anthropic-version", anthropicVersion)

	// Forward all client-supplied fingerprint headers so the upstream sees
	// the real Claude Code SDK fingerprint, not a Go-proxy fingerprint.
	//
	// Background: without this, upstreams that distinguish "real CC client"
	// vs "proxy traffic" (verified against open.bigmodel.cn during peak hours)
	// single us out with 1302 rate-limit errors even when the account has
	// plenty of RPM/TPM headroom — direct-connect from the same client works
	// fine. Forwarding the SDK's own fingerprint headers makes the proxied
	// request indistinguishable from a direct one.
	//
	// Forwarded:
	//   - anthropic-beta            (prompt-caching, thinking, claude-code-*, etc.)
	//   - User-Agent                (claude-cli/x.y.z, anthropic-sdk-typescript/...)
	//   - x-stainless-*             (SDK-emitted os/arch/lang/runtime/version)
	//   - x-app, x-client-*         (occasionally used by CC variants)
	for name, values := range c.Request.Header {
		lower := strings.ToLower(name)
		if lower == "anthropic-beta" ||
			lower == "user-agent" ||
			strings.HasPrefix(lower, "x-stainless-") ||
			strings.HasPrefix(lower, "x-client-") ||
			lower == "x-app" {
			req.Header[name] = append([]string(nil), values...)
		}
	}

	// Model-specific beta merge: only apply when the client didn't supply its
	// own anthropic-beta (otherwise we'd overwrite the real CC fingerprint).
	// https://x.com/alexalbert__/status/1812921642143900036
	if c.Request.Header.Get("anthropic-beta") == "" {
		if strings.HasPrefix(meta.ActualModelName, "claude-3-5-sonnet") {
			req.Header.Set("anthropic-beta", "max-tokens-3-5-sonnet-2024-07-15")
		}
	}

	return nil
}

func (a *Adaptor) ConvertRequest(c *gin.Context, relayMode int, request *model.GeneralOpenAIRequest) (any, error) {
	if request == nil {
		return nil, errors.New("request is nil")
	}
	return ConvertRequest(*request), nil
}

func (a *Adaptor) ConvertImageRequest(request *model.ImageRequest) (any, error) {
	if request == nil {
		return nil, errors.New("request is nil")
	}
	return request, nil
}

func (a *Adaptor) DoRequest(c *gin.Context, meta *meta.Meta, requestBody io.Reader) (*http.Response, error) {
	return adaptor.DoRequestHelper(a, c, meta, requestBody)
}

func (a *Adaptor) DoResponse(c *gin.Context, resp *http.Response, meta *meta.Meta) (usage *model.Usage, err *model.ErrorWithStatusCode) {
	if meta.IsStream {
		err, usage = StreamHandler(c, resp)
	} else {
		err, usage = Handler(c, resp, meta.PromptTokens, meta.ActualModelName)
	}
	return
}

func (a *Adaptor) GetModelList() []string {
	return ModelList
}

func (a *Adaptor) GetChannelName() string {
	return "anthropic"
}
