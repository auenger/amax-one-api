package mcp

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
)

// HandleStreamableHTTP handles MCP requests via the Streamable HTTP transport.
// The client sends a single POST with a JSON-RPC request and receives a
// JSON-RPC response. No authentication is performed.
func HandleStreamableHTTP(c *gin.Context) {
	// No auth: session identity is anonymous (tokenID/userID = 0).

	// Get or create a session from the header.
	sessionID := c.GetHeader("Mcp-Session-Id")
	var session *MCPSession
	if sessionID != "" {
		session = GlobalSessions.Get(sessionID)
	}
	if session == nil {
		session = NewSession(0, 0)
		GlobalSessions.Put(session)
	}

	// Parse the JSON-RPC request.
	req, err := ParseRequest(c.Request.Body)
	if err != nil {
		resp := &JSONRPCResponse{
			JSONRPC: "2.0",
			Error:   ErrParseError,
		}
		c.JSON(http.StatusOK, resp)
		return
	}

	// Handle the message.
	resp := HandleMessage(c.Request.Context(), req, session)

	// For notifications (no ID), return 202 Accepted with no body.
	if IsNotification(req) {
		c.Status(http.StatusAccepted)
		return
	}

	// Set session ID header and write response.
	c.Header("Mcp-Session-Id", session.ID)
	c.Header("Content-Type", "application/json")

	data, err := json.Marshal(resp)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"error":   ErrInternal,
		})
		return
	}
	c.Data(http.StatusOK, "application/json", data)
}
