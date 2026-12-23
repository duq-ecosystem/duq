package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"sync/atomic"
	"testing"
	"testing/synctest"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// streams counts the requests a handler is serving.
type streams struct{ open atomic.Int64 }

func (s *streams) wrap(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		s.open.Add(1)
		defer s.open.Add(-1)
		h.ServeHTTP(w, req)
	})
}

// answer is the handler of the tools of these tests.
func answer(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
	return &sdk.CallToolResult{}, nil
}

func TestPipelineTheClientHearsAServerSayThatItsListChanged(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		server := newServer(&sdk.Tool{Name: "a", InputSchema: json.RawMessage(`{"type":"object"}`)})
		held := &streams{}
		handler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, &sdk.StreamableHTTPOptions{Stateless: true})
		client := newClient(t, handlerTransport{t: t, handler: held.wrap(handler)}, resultLimit, bodyLimit, discard)

		listing, err := either(client.Tools(t.Context(), connectors.Server{URL: "http://server.test/mcp", Transport: connectors.StreamableHTTP}))
		if err != nil || len(listing.Tools) != 1 {
			t.Fatalf("Tools() = %+v, %v; want the one tool, nil", listing.Tools, err)
		}
		synctest.Wait()
		select {
		case <-listing.Changed:
			t.Fatal("the listing is changed before the server said so")
		default:
		}

		server.AddTool(&sdk.Tool{Name: "b", InputSchema: json.RawMessage(`{"type":"object"}`)}, answer)

		<-listing.Changed
		listing.Close()
		synctest.Wait()
		if open := held.open.Load(); open != 0 {
			t.Errorf("after Close the server serves %d requests of the client; want none", open)
		}
	})
}

func TestPipelineAServerThatCannotSayItsListChangedIsNotListenedTo(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		server := newServer(&sdk.Tool{Name: "a", InputSchema: json.RawMessage(`{"type":"object"}`)})
		held := &streams{}
		handler := sdk.NewSSEHandler(func(*http.Request) *sdk.Server { return server }, nil)
		client := newClient(t, handlerTransport{t: t, handler: held.wrap(handler)}, resultLimit, bodyLimit, discard)

		listing, err := either(client.Tools(t.Context(), connectors.Server{URL: "http://server.test/sse", Transport: connectors.SSE}))
		if err != nil || len(listing.Tools) != 1 {
			t.Fatalf("Tools() = %+v, %v; want the one tool, nil", listing.Tools, err)
		}
		synctest.Wait()
		open := held.open.Load()

		server.AddTool(&sdk.Tool{Name: "b", InputSchema: json.RawMessage(`{"type":"object"}`)}, answer)

		synctest.Wait()
		select {
		case <-listing.Changed:
			t.Error("the listing of a server Duq does not hear is changed")
		default:
		}
		if open != 0 {
			t.Errorf("after Tools() the server serves %d requests of the client; want none", open)
		}
		listing.Close()
	})
}
