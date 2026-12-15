// Package tools is a double of a domain's tool server for tests: an MCP server (streamable HTTP) with one tool, echo,
// that returns "<name>: <text>", or the tool error "boom" for the text "boom".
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

// Start serves the double named name until the test ends and returns its URL. When secret is not empty, a request
// without "Authorization: Bearer <secret>" is answered with 401.
func Start(t *testing.T, name, secret string) string {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: name}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "echo"}, func(_ context.Context, _ *mcp.CallToolRequest, in echoInput) (*mcp.CallToolResult, any, error) {
		if in.Text == "boom" {
			return nil, nil, errors.New("boom")
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: name + ": " + in.Text}}}, nil, nil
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
