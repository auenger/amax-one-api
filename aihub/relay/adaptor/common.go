package adaptor

import (
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/yzw/aihub/common/client"
	"github.com/yzw/aihub/relay/meta"
	"io"
	"net/http"
	"strings"
	"time"
)

func SetupCommonRequestHeader(c *gin.Context, req *http.Request, meta *meta.Meta) {
	req.Header.Set("Content-Type", c.Request.Header.Get("Content-Type"))
	req.Header.Set("Accept", c.Request.Header.Get("Accept"))
	if meta.IsStream && c.Request.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "text/event-stream")
	}
}

// ForwardClientFingerprint copies the client-supplied SDK fingerprint headers
// onto the upstream request so the provider sees a real client (e.g. the
// Claude Code SDK) instead of a Go proxy with the default
// "Go-http-client/1.1" User-Agent that net/http injects when no UA is set.
//
// Background: some upstreams distinguish "real SDK client" vs "proxy traffic"
// (verified against open.bigmodel.cn / Zhipu during peak hours) and single
// proxied traffic out with 1302 rate-limit errors even when the account has
// plenty of RPM/TPM headroom — a direct connection from the same client works
// fine. Forwarding the SDK's own fingerprint makes a proxied request
// indistinguishable from a direct one.
//
// This MUST be called by every adaptor whose upstream performs such checks
// (notably zhipu). It is a no-op when the client supplied none of these
// headers, so OpenAI-entrypoint clients that don't emit an SDK fingerprint
// are unaffected.
//
// Forwarded:
//   - anthropic-beta            (prompt-caching, thinking, claude-code-*, etc.)
//   - User-Agent                (claude-cli/x.y.z, anthropic-sdk-typescript/...)
//   - x-stainless-*             (SDK-emitted os/arch/lang/runtime/version)
//   - x-app, x-client-*         (occasionally used by CC variants)
func ForwardClientFingerprint(c *gin.Context, req *http.Request) {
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
}

func DoRequestHelper(a Adaptor, c *gin.Context, meta *meta.Meta, requestBody io.Reader) (*http.Response, error) {
	fullRequestURL, err := a.GetRequestURL(meta)
	if err != nil {
		return nil, fmt.Errorf("get request url failed: %w", err)
	}
	req, err := http.NewRequest(c.Request.Method, fullRequestURL, requestBody)
	if err != nil {
		return nil, fmt.Errorf("new request failed: %w", err)
	}
	err = a.SetupRequestHeader(c, req, meta)
	if err != nil {
		return nil, fmt.Errorf("setup request header failed: %w", err)
	}
	resp, err := DoRequest(c, req)
	if err != nil {
		return nil, fmt.Errorf("do request failed: %w", err)
	}
	// Record t_upstream (upstream response received) timestamp
	c.Set("timing_t_upstream", time.Now().UnixMilli())
	return resp, nil
}

func DoRequest(c *gin.Context, req *http.Request) (*http.Response, error) {
	resp, err := client.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp == nil {
		return nil, errors.New("resp is nil")
	}
	_ = req.Body.Close()
	_ = c.Request.Body.Close()
	return resp, nil
}
