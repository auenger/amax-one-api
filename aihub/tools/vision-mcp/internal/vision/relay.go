// Package vision implements the image-analysis relay. It supports both
// OpenAI-compatible (chat/completions + image_url) and Anthropic Messages API
// (v1/messages + image source) upstream protocols, selected via
// cfg.Upstream.Protocol.
//
// OpenAI:  base_url/chat/completions, image passed as image_url (URL/data: URI).
// Anthropic: base_url/v1/messages, image downloaded and sent as inline base64.
package vision

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"vision-mcp/internal/config"
)

var (
	cfg    *config.Config
	client = &http.Client{Timeout: 60 * time.Second}
)

// Init stores the loaded configuration for later CallVision invocations.
func Init(c *config.Config) {
	cfg = c
}

// CallVision sends the image + prompt to the upstream multimodal model and
// returns the model's textual answer. The protocol (openai / anthropic) is
// selected by cfg.Upstream.Protocol.
func CallVision(ctx context.Context, image, prompt string) (string, error) {
	if cfg == nil {
		return "", fmt.Errorf("vision not initialized")
	}
	switch cfg.Upstream.Protocol {
	case "anthropic":
		return callAnthropic(ctx, image, prompt)
	default:
		return callOpenAI(ctx, image, prompt)
	}
}

// ---------------------------------------------------------------------------
// OpenAI protocol — POST {base}/chat/completions, image as image_url
// ---------------------------------------------------------------------------

func callOpenAI(ctx context.Context, image, prompt string) (string, error) {
	messages := []map[string]interface{}{}
	if cfg.Tool.SystemPrompt != "" {
		messages = append(messages, map[string]interface{}{
			"role":    "system",
			"content": cfg.Tool.SystemPrompt,
		})
	}
	messages = append(messages, map[string]interface{}{
		"role": "user",
		"content": []map[string]interface{}{
			{
				"type":      "image_url",
				"image_url": map[string]interface{}{"url": image},
			},
			{
				"type": "text",
				"text": prompt,
			},
		},
	})

	body := map[string]interface{}{
		"model":    cfg.Upstream.Model,
		"messages": messages,
		"stream":   false,
	}
	if cfg.Tool.MaxTokens > 0 {
		body["max_tokens"] = cfg.Tool.MaxTokens
	}

	return sendOpenAI(ctx, body)
}

func sendOpenAI(ctx context.Context, requestBody map[string]interface{}) (string, error) {
	bodyJSON, err := json.Marshal(requestBody)
	if err != nil {
		return "", fmt.Errorf("marshal request: %w", err)
	}

	url := strings.TrimRight(cfg.Upstream.BaseURL, "/") + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyJSON))
	if err != nil {
		return "", fmt.Errorf("build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+cfg.Upstream.APIKey)

	resp, err := client.Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("upstream request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("upstream returned %d: %s", resp.StatusCode, truncate(string(respBody), 500))
	}

	var chatResp struct {
		Choices []struct {
			Message struct {
				Content interface{} `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(respBody, &chatResp); err != nil {
		return "", fmt.Errorf("parse response: %w (%s)", err, truncate(string(respBody), 200))
	}
	if chatResp.Error != nil {
		return "", fmt.Errorf("API error: %s", chatResp.Error.Message)
	}
	if len(chatResp.Choices) == 0 {
		return "", fmt.Errorf("empty response from model")
	}
	return extractContent(chatResp.Choices[0].Message.Content), nil
}

// ---------------------------------------------------------------------------
// Anthropic protocol — POST {base}/v1/messages, image as base64 source
// ---------------------------------------------------------------------------

func callAnthropic(ctx context.Context, image, prompt string) (string, error) {
	imageData, mediaType, err := resolveImage(ctx, image)
	if err != nil {
		return "", fmt.Errorf("resolve image: %w", err)
	}

	userContent := []map[string]interface{}{
		{
			"type": "image",
			"source": map[string]interface{}{
				"type":       "base64",
				"media_type": mediaType,
				"data":       imageData,
			},
		},
		{
			"type": "text",
			"text": prompt,
		},
	}

	body := map[string]interface{}{
		"model":      cfg.Upstream.Model,
		"max_tokens": cfg.Tool.MaxTokens,
		"messages": []map[string]interface{}{
			{"role": "user", "content": userContent},
		},
	}
	if cfg.Tool.MaxTokens <= 0 {
		body["max_tokens"] = 1024 // Anhtropic requires a positive value
	}
	if cfg.Tool.SystemPrompt != "" {
		body["system"] = cfg.Tool.SystemPrompt
	}

	bodyJSON, err := json.Marshal(body)
	if err != nil {
		return "", fmt.Errorf("marshal request: %w", err)
	}

	url := strings.TrimRight(cfg.Upstream.BaseURL, "/") + "/v1/messages"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyJSON))
	if err != nil {
		return "", fmt.Errorf("build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", cfg.Upstream.APIKey)
	httpReq.Header.Set("anthropic-version", "2023-06-01")

	resp, err := client.Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("upstream request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("upstream returned %d: %s", resp.StatusCode, truncate(string(respBody), 500))
	}

	var anthropicResp struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(respBody, &anthropicResp); err != nil {
		return "", fmt.Errorf("parse response: %w (%s)", err, truncate(string(respBody), 200))
	}
	if anthropicResp.Error != nil {
		return "", fmt.Errorf("API error: %s", anthropicResp.Error.Message)
	}
	if len(anthropicResp.Content) == 0 {
		return "", fmt.Errorf("empty response from model")
	}
	// Return the first text block.
	for _, block := range anthropicResp.Content {
		if block.Type == "text" {
			return block.Text, nil
		}
	}
	return "", fmt.Errorf("no text block in response")
}

// ---------------------------------------------------------------------------
// Image resolution — handles both data: URIs and remote URLs
// ---------------------------------------------------------------------------

// resolveImage takes an image reference (data: URI or HTTP(S) URL) and returns
// the base64-encoded data and the MIME media type required by the Anthropic API.
func resolveImage(ctx context.Context, image string) (data string, mediaType string, err error) {
	if strings.HasPrefix(image, "data:") {
		return parseDataURI(image)
	}
	return downloadAndEncode(ctx, image)
}

// parseDataURI extracts base64 data and media type from a data: URI.
// Format: data:[<mediatype>][;base64],<data>
func parseDataURI(uri string) (data, mediaType string, err error) {
	comma := strings.Index(uri, ",")
	if comma == -1 {
		return "", "", fmt.Errorf("invalid data URI: missing comma")
	}
	header := uri[:comma]
	payload := uri[comma+1:]

	// Strip "data:" prefix.
	header = strings.TrimPrefix(header, "data:")

	parts := strings.Split(header, ";")
	mediaType = parts[0]
	if mediaType == "" {
		mediaType = "image/png"
	}
	// Normalise short forms.
	if mediaType == "image/jpg" {
		mediaType = "image/jpeg"
	}
	return payload, mediaType, nil
}

// downloadAndEncode downloads an image from url and returns its base64 data
// and best-guess media type.
func downloadAndEncode(ctx context.Context, url string) (data, mediaType string, err error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", "", fmt.Errorf("create download request: %w", err)
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return "", "", fmt.Errorf("download image: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", "", fmt.Errorf("read image body: %w", err)
	}

	// Try Content-Type header first; fall back to URL extension.
	mediaType = resp.Header.Get("Content-Type")
	if mediaType == "" || strings.HasPrefix(mediaType, "application/octet-stream") {
		mediaType = mimeTypeByExt(url)
	}
	if mediaType == "image/jpg" {
		mediaType = "image/jpeg"
	}

	data = base64.StdEncoding.EncodeToString(body)
	return data, mediaType, nil
}

var mimeByExt = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".gif":  "image/gif",
	".webp": "image/webp",
}

func mimeTypeByExt(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	if m, ok := mimeByExt[ext]; ok {
		return m
	}
	return "image/png"
}

// ---------------------------------------------------------------------------
// Shared helpers
// ---------------------------------------------------------------------------

// extractContent handles both string and structured (array of content blocks)
// response formats returned by different OpenAI-compatible providers.
func extractContent(content interface{}) string {
	switch c := content.(type) {
	case string:
		return c
	case []interface{}:
		var text string
		for _, item := range c {
			if m, ok := item.(map[string]interface{}); ok {
				if t, ok := m["text"].(string); ok {
					text += t
				}
			}
		}
		return text
	default:
		return fmt.Sprintf("%v", c)
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}