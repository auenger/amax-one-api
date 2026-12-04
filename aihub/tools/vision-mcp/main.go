// Command vision-mcp is a standalone, dependency-free MCP server that exposes
// a single image-analysis tool (vision_analyze). It forwards requests to one
// configured OpenAI-compatible multimodal model. No auth, no DB, no Redis.
//
// Extracted from the AIHub project (aihub/mcp + aihub/controller/mcp_builtin.go),
// slimmed to remove all channel/distributor/billing coupling.
package main

import (
	"flag"
	"fmt"
	"log"

	"github.com/gin-gonic/gin"

	"vision-mcp/internal/config"
	"vision-mcp/internal/mcp"
	"vision-mcp/internal/tool"
	"vision-mcp/internal/vision"
)

func main() {
	configPath := flag.String("c", "config.yaml", "path to config file")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	vision.Init(cfg)
	tool.Init(cfg)

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())

	// The single MCP endpoint. No auth middleware — this is an internal free tool.
	r.POST("/mcp", mcp.HandleStreamableHTTP)
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"ok": true})
	})

	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	log.Printf("vision-mcp listening on %s | upstream=%s model=%s tool=%s",
		addr, cfg.Upstream.BaseURL, cfg.Upstream.Model, cfg.Tool.Name)
	if err := r.Run(addr); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
}
