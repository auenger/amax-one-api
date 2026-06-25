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

	// Forward the client SDK fingerprint (User-Agent, x-stainless-*, anthropic-beta,
	// ...) so the upstream sees a real client instead of a Go proxy. See
	// adaptor.ForwardClientFingerprint for the full rationale.
	adaptor.ForwardClientFingerprint(c, req)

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
