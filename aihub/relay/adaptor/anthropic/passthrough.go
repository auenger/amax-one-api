package anthropic

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/yzw/aihub/common"
	"github.com/yzw/aihub/common/logger"
	"github.com/yzw/aihub/relay/adaptor/openai"
	"github.com/yzw/aihub/relay/model"
)

// PassthroughHandler writes the upstream Anthropic non-stream response body to
// the client verbatim (no Claude→OpenAI conversion) and extracts the real
// token usage for billing. Used by the native passthrough path
// (controller.relayAnthropicNative) when the selected channel is itself an
// Anthropic-protocol endpoint (e.g. Zhipu's anthropic-compatible API).
//
// Why passthrough instead of ConvertRequest/DoResponse: the double conversion
// (Claude→OpenAI→Claude) drops cache_control, thinking blocks and flattens the
// structured system prompt, which upstreams use to fingerprint "real Claude
// Code client" vs "proxy traffic" → 1302 rate limits. Forwarding the original
// body verbatim makes the proxied request byte-identical to a direct one.
func PassthroughHandler(c *gin.Context, resp *http.Response) (*model.ErrorWithStatusCode, *model.Usage) {
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return openai.ErrorWrapper(err, "read_response_body_failed", http.StatusInternalServerError), nil
	}
	if closeErr := resp.Body.Close(); closeErr != nil {
		logger.SysError("close response body failed: " + closeErr.Error())
	}

	// Detect an error payload (some upstreams return 200 with an error body).
	var probe Response
	if json.Unmarshal(body, &probe) == nil && probe.Error.Type != "" {
		return &model.ErrorWithStatusCode{
			StatusCode: resp.StatusCode,
			Error: model.Error{
				Message: probe.Error.Message,
				Type:    probe.Error.Type,
				Code:    probe.Error.Type,
			},
		}, nil
	}

	// Write the raw Anthropic JSON response back to the client unchanged.
	c.Writer.Header().Set("Content-Type", "application/json")
	c.Writer.WriteHeader(resp.StatusCode)
	_, _ = c.Writer.Write(body)

	// Total billed input includes prompt-caching tokens (cache_creation /
	// cache_read), which Anthropic reports separately from input_tokens.
	// Claude Code uses caching heavily, so these usually dominate.
	totalInput := probe.Usage.TotalInputTokens()
	usage := &model.Usage{
		PromptTokens:     totalInput,
		CompletionTokens: probe.Usage.OutputTokens,
		TotalTokens:      totalInput + probe.Usage.OutputTokens,
	}
	return nil, usage
}

// PassthroughStreamHandler forwards the upstream Anthropic SSE stream to the
// client byte-for-byte (preserving event:/id:/data: lines and blank lines,
// unlike StreamHandler which only emits converted OpenAI data: lines) while
// side-channel-parsing usage from the message_start and message_delta events.
func PassthroughStreamHandler(c *gin.Context, resp *http.Response) (*model.ErrorWithStatusCode, *model.Usage) {
	common.SetEventStreamHeaders(c)

	reader := bufio.NewReader(resp.Body)
	flusher, _ := c.Writer.(http.Flusher)

	var usage model.Usage
	for {
		lineBytes, err := reader.ReadBytes('\n')
		if len(lineBytes) > 0 {
			if _, werr := c.Writer.Write(lineBytes); werr != nil {
				logger.SysError("passthrough stream write failed: " + werr.Error())
				break
			}
			if flusher != nil {
				flusher.Flush()
			}
			// Side-channel usage extraction from data: lines only.
			// Anthropic streaming reports usage in two events:
			//   - message_start: message.usage.{input_tokens, cache_creation_input_tokens,
			//     cache_read_input_tokens, output_tokens(=1)}
			//   - message_delta: usage.output_tokens (cumulative final)
			// Input tokens (incl. cache) are read from wherever they appear;
			// output is taken only from message_delta to avoid the initial
			// output_tokens=1 from message_start. See Usage.TotalInputTokens
			// for why cache fields must be included.
			line := strings.TrimSpace(string(lineBytes))
			if strings.HasPrefix(line, "data:") {
				data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
				if data != "" && data != "[DONE]" {
					var ev StreamResponse
					if json.Unmarshal([]byte(data), &ev) == nil {
						if ev.Message != nil {
							usage.PromptTokens += ev.Message.Usage.TotalInputTokens()
						}
						if ev.Usage != nil {
							usage.PromptTokens += ev.Usage.TotalInputTokens()
							usage.CompletionTokens += ev.Usage.OutputTokens
						}
					}
				}
			}
		}
		if err != nil {
			if err != io.EOF {
				logger.SysError("passthrough stream read failed: " + err.Error())
			}
			break
		}
	}
	if closeErr := resp.Body.Close(); closeErr != nil {
		logger.SysError("close stream body failed: " + closeErr.Error())
	}
	return nil, &usage
}
