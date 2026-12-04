// Package tool wires the single vision_analyze tool into the MCP protocol layer
// by injecting ToolsListHandler / ToolsCallHandler. This is the rewritten,
// DB-free counterpart of aihub/mcp/handler.go + aihub/mcp/builtin.go's tool
// registration.
package tool

import (
	"context"
	"encoding/json"

	"vision-mcp/internal/config"
	"vision-mcp/internal/mcp"
	"vision-mcp/internal/vision"
)

var toolName string

// Init registers the vision_analyze tool handlers with the MCP layer.
func Init(cfg *config.Config) {
	toolName = cfg.Tool.Name
	if toolName == "" {
		toolName = "vision_analyze"
	}
	mcp.ToolsListHandler = handleToolsList
	mcp.ToolsCallHandler = handleToolsCall
}

// visionAnalyzeInputSchema mirrors aihub/mcp/builtin.go:14-27.
var visionAnalyzeInputSchema = map[string]interface{}{
	"type": "object",
	"properties": map[string]interface{}{
		"image": map[string]interface{}{
			"type":        "string",
			"description": "Image URL or base64 encoded image data (data:image/...;base64,...)",
		},
		"prompt": map[string]interface{}{
			"type":        "string",
			"description": "The prompt describing what you want to know about the image",
		},
	},
	"required": []string{"image", "prompt"},
}

func handleToolsList(_ context.Context, req *mcp.JSONRPCRequest, _ *mcp.MCPSession) *mcp.JSONRPCResponse {
	return &mcp.JSONRPCResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result: map[string]interface{}{
			"tools": []map[string]interface{}{
				{
					"name":        toolName,
					"description": "Analyze an image using a multimodal vision model. Provide an image (URL or base64 data URI) and a prompt describing what you want to know about the image.",
					"inputSchema": visionAnalyzeInputSchema,
				},
			},
		},
	}
}

func handleToolsCall(ctx context.Context, req *mcp.JSONRPCRequest, _ *mcp.MCPSession) *mcp.JSONRPCResponse {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments,omitempty"`
	}
	if req.Params != nil {
		_ = json.Unmarshal(req.Params, &params)
	}

	if params.Name != toolName {
		return toolError(req.ID, "tool not found: "+params.Name)
	}

	var args struct {
		Image  string `json:"image"`
		Prompt string `json:"prompt"`
	}
	if len(params.Arguments) == 0 {
		return toolError(req.ID, "image and prompt are required")
	}
	if err := json.Unmarshal(params.Arguments, &args); err != nil {
		return toolError(req.ID, "invalid arguments: "+err.Error())
	}
	if args.Image == "" || args.Prompt == "" {
		return toolError(req.ID, "image and prompt are required")
	}

	result, err := vision.CallVision(ctx, args.Image, args.Prompt)
	if err != nil {
		return toolError(req.ID, "vision analysis failed: "+err.Error())
	}

	// MCP tools/call success result shape (mirrors aihub/mcp/builtin.go:136-145).
	return &mcp.JSONRPCResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result: map[string]interface{}{
			"content": []map[string]interface{}{
				{
					"type": "text",
					"text": result,
				},
			},
		},
	}
}

func toolError(id json.RawMessage, message string) *mcp.JSONRPCResponse {
	return &mcp.JSONRPCResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error:   &mcp.JSONRPCError{Code: -32603, Message: message},
	}
}
