// Package tools is a double of a domain's tool server or runner for tests: an MCP server (streamable HTTP) with the
// tools echo and run, which return "<name>: <text>" for their argument, or the tool error "boom" for the text "boom".
package tools

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// echoInput is the input of the tool echo.
type echoInput struct {
	Text string `json:"text"`
}

// runInput is the input of the tool run.
type runInput struct {
	Task string `json:"task"`
}

// Start serves the double named name until the test ends and returns its URL. When secret is not empty, a request
// without "Authorization: Bearer <secret>" is answered with 401.
func Start(t *testing.T, name, secret string) string {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: name}, nil)
	answer := func(text string) (*mcp.CallToolResult, any, error) {
		if text == "boom" {
			return nil, nil, errors.New("boom")
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: name + ": " + text}}}, nil, nil
	}
	mcp.AddTool(server, &mcp.Tool{Name: "echo"}, func(_ context.Context, _ *mcp.CallToolRequest, in echoInput) (*mcp.CallToolResult, any, error) {
		return answer(in.Text)
	})
	mcp.AddTool(server, &mcp.Tool{Name: "run"}, func(_ context.Context, _ *mcp.CallToolRequest, in runInput) (*mcp.CallToolResult, any, error) {
		return answer(in.Task)
	})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if secret != "" && r.Header.Get("Authorization") != "Bearer "+secret {
			http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
			return
		}
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}
