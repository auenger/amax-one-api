// Package config loads the vision-mcp configuration from a YAML file with
// environment-variable overrides.
package config

import (
	"fmt"
	"os"
	"strconv"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server   ServerConfig   `yaml:"server"`
	Upstream UpstreamConfig `yaml:"upstream"`
	Tool     ToolConfig     `yaml:"tool"`
}

type ServerConfig struct {
	Host string `yaml:"host"`
	Port int    `yaml:"port"`
}

type UpstreamConfig struct {
	Protocol string `yaml:"protocol"` // "openai" (default, for /chat/completions) or "anthropic" (for /v1/messages)
	BaseURL  string `yaml:"base_url"` // OpenAI-compatible base URL, e.g. https://open.bigmodel.cn/api/paas/v4
	APIKey   string `yaml:"api_key"`  // Bearer token for the upstream
	Model    string `yaml:"model"`    // Multimodal model name, e.g. glm-4v-plus
}

type ToolConfig struct {
	Name         string `yaml:"name"`          // MCP tool name (default: vision_analyze)
	SystemPrompt string `yaml:"system_prompt"` // Optional system prompt prepended to each call
	MaxTokens    int    `yaml:"max_tokens"`    // Optional; 0 means omit the field
}

// Load reads the YAML config at path (falling back to defaults when the file is
// absent), then applies VISION_MCP_* environment-variable overrides, and finally
// validates that the required upstream fields are set.
func Load(path string) (*Config, error) {
	cfg := &Config{
		Server:   ServerConfig{Host: "0.0.0.0", Port: 8088},
		Upstream: UpstreamConfig{Protocol: "openai"},
		Tool:     ToolConfig{Name: "vision_analyze", MaxTokens: 1024},
	}

	if data, err := os.ReadFile(path); err == nil {
		if err := yaml.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	// Environment-variable overrides (handy for Docker / CI without leaking keys into files).
	envStr("VISION_MCP_SERVER_HOST", &cfg.Server.Host)
	envInt("VISION_MCP_SERVER_PORT", &cfg.Server.Port)
	envStr("VISION_MCP_UPSTREAM_BASE_URL", &cfg.Upstream.BaseURL)
	envStr("VISION_MCP_UPSTREAM_API_KEY", &cfg.Upstream.APIKey)
	envStr("VISION_MCP_UPSTREAM_MODEL", &cfg.Upstream.Model)
	envStr("VISION_MCP_UPSTREAM_PROTOCOL", &cfg.Upstream.Protocol)
	envStr("VISION_MCP_TOOL_NAME", &cfg.Tool.Name)
	envStr("VISION_MCP_TOOL_SYSTEM_PROMPT", &cfg.Tool.SystemPrompt)
	envInt("VISION_MCP_TOOL_MAX_TOKENS", &cfg.Tool.MaxTokens)

	if cfg.Upstream.BaseURL == "" || cfg.Upstream.APIKey == "" || cfg.Upstream.Model == "" {
		return nil, fmt.Errorf("upstream.base_url / upstream.api_key / upstream.model are required (set in %s or via VISION_MCP_UPSTREAM_* env)", path)
	}
	if cfg.Tool.Name == "" {
		cfg.Tool.Name = "vision_analyze"
	}
	return cfg, nil
}

func envStr(key string, dst *string) {
	if v := os.Getenv(key); v != "" {
		*dst = v
	}
}

func envInt(key string, dst *int) {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			*dst = n
		}
	}
}
