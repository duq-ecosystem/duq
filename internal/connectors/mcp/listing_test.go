package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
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

		session, failed, err := client.Open(t.Context(), connectors.Server{URL: "http://server.test/mcp", Transport: connectors.StreamableHTTP})
		if failed.Occurred() || err != nil {
			t.Fatalf("Open() = %+v, %v; want a session", failed, err)
		}
		changed := session.Changed()
		if listed, err := either(session.Tools(t.Context())); err != nil || len(listed) != 1 {
			t.Fatalf("Tools() = %+v, %v; want the one tool, nil", listed, err)
		}
		synctest.Wait()
		select {
		case <-changed:
			t.Fatal("the list is changed before the server said so")
		default:
		}

		server.AddTool(&sdk.Tool{Name: "b", InputSchema: json.RawMessage(`{"type":"object"}`)}, answer)

		<-changed
		next := session.Changed()
		if listed, err := either(session.Tools(t.Context())); err != nil || len(listed) != 2 {
			t.Fatalf("Tools() after the server said so = %+v, %v; want both tools, read in the same session", listed, err)
		}
		synctest.Wait()
		select {
		case <-next:
			t.Error("the list read after the server said it changed is changed again; want it to stand until the server says so again")
		default:
		}
		session.Close()
		synctest.Wait()
		if open := held.open.Load(); open != 0 {
			t.Errorf("after Close the server serves %d requests of the client; want none", open)
		}
	})
}

// pre2026 wraps a StreamableHTTPHandler so that it rejects server/discover (2026-07-28), causing the SDK client to
// negotiate an older protocol revision over streamable HTTP.
func pre2026(t *testing.T, inner http.Handler) http.Handler {
	t.Helper()
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Body == nil {
			inner.ServeHTTP(w, req)
			return
		}
		body, err := io.ReadAll(req.Body)
		if err == nil && strings.Contains(string(body), `"server/discover"`) {
			var msg struct {
				ID json.RawMessage `json:"id"`
			}
			if err := json.Unmarshal(body, &msg); err != nil {
				t.Errorf("unmarshal server/discover: %v", err)
			}
			w.Header().Set("Content-Type", "application/json")
			if _, err := w.Write([]byte(`{"jsonrpc":"2.0","id":` + string(msg.ID) + `,"error":{"code":-32601,"message":"method not found"}}`)); err != nil {
				t.Errorf("write error response: %v", err)
			}
			return
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		inner.ServeHTTP(w, req)
	})
}

func TestPipelineAServerThatCannotSayItsListChangedIsNotListenedTo(t *testing.T) {
	t.Parallel()
	tool := &sdk.Tool{Name: "a", InputSchema: json.RawMessage(`{"type":"object"}`)}
	silent := sdk.NewServer(&sdk.Implementation{Name: "test", Version: "1.0.0"}, &sdk.ServerOptions{
		Capabilities: &sdk.ServerCapabilities{Tools: &sdk.ToolCapabilities{}},
	})
	silent.AddTool(tool, answer)
	older := newServer(tool)
	for _, c := range []struct {
		name    string
		server  *sdk.Server
		handler http.Handler
		at      connectors.Server
	}{
		{
			name: "does_not_declare_it", server: silent,
			handler: sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return silent }, &sdk.StreamableHTTPOptions{Stateless: true}),
			at:      connectors.Server{URL: "http://server.test/mcp", Transport: connectors.StreamableHTTP},
		},
		{
			name: "streamable_http_older_revision", server: older,
			handler: pre2026(t, sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return older }, nil)),
			at:      connectors.Server{URL: "http://server.test/mcp", Transport: connectors.StreamableHTTP},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				held := &streams{}
				client := newClient(t, handlerTransport{t: t, handler: held.wrap(c.handler)}, resultLimit, bodyLimit, discard)

				session, failed, err := client.Open(t.Context(), c.at)
				if failed.Occurred() || err != nil {
					t.Fatalf("Open() = %+v, %v; want a session", failed, err)
				}
				if got := session.Changed(); got != nil {
					t.Errorf("Changed() = %v; want nil for a server whose changes cannot be heard", got)
				}
				if listed, err := either(session.Tools(t.Context())); err != nil || len(listed) != 1 {
					t.Fatalf("Tools() = %+v, %v; want the one tool, nil", listed, err)
				}

				c.server.AddTool(&sdk.Tool{Name: "b", InputSchema: json.RawMessage(`{"type":"object"}`)}, answer)

				synctest.Wait()
				select {
				case <-session.Ended():
					t.Error("the session of a server Duq does not hear is ended; want it open until its close")
				default:
				}
				session.Close()
				synctest.Wait()
				if open := held.open.Load(); open != 0 {
					t.Errorf("after Close the server serves %d requests of the client; want none", open)
				}
			})
		})
	}
}

func TestPipelineSSEAndStdioWithListChangedAreHeard(t *testing.T) {
	t.Parallel()
	tool := &sdk.Tool{Name: "a", InputSchema: json.RawMessage(`{"type":"object"}`)}
	t.Run("sse_with_listChanged", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			srv := newServer(tool)
			held := &streams{}
			handler := sdk.NewSSEHandler(func(*http.Request) *sdk.Server { return srv }, nil)
			client := newClient(t, handlerTransport{t: t, handler: held.wrap(handler)}, resultLimit, bodyLimit, discard)
			session, failed, err := client.Open(t.Context(), connectors.Server{URL: "http://server.test/sse", Transport: connectors.SSE})
			if failed.Occurred() || err != nil {
				t.Fatalf("Open() = %+v, %v; want a session", failed, err)
			}
			changed := session.Changed()
			if changed == nil {
				t.Fatal("Changed() = nil; want a channel for SSE with tools.listChanged")
			}
			srv.AddTool(&sdk.Tool{Name: "b", InputSchema: json.RawMessage(`{"type":"object"}`)}, answer)
			<-changed
			session.Close()
			synctest.Wait()
			if open := held.open.Load(); open != 0 {
				t.Errorf("after Close the server serves %d requests; want none", open)
			}
		})
	})
	t.Run("stdio_with_and_without_listChanged", func(t *testing.T) {
		t.Parallel()
		for _, declared := range []bool{true, false} {
			srv := sdk.NewServer(&sdk.Implementation{Name: "test", Version: "1.0.0"}, &sdk.ServerOptions{
				Capabilities: &sdk.ServerCapabilities{Tools: &sdk.ToolCapabilities{ListChanged: declared}},
			})
			srv.AddTool(tool, answer)
			ended := make(chan struct{})
			client := packaged(t, bodyLimit, func(connectors.Package, map[string]string) (io.ReadWriteCloser, error) {
				near, far := net.Pipe()
				go func() {
					_ = srv.Run(context.WithoutCancel(t.Context()), &sdk.IOTransport{Reader: far, Writer: far}) //nolint:errcheck // ends with pipe
				}()
				return ran{near, sync.OnceFunc(func() { close(ended) })}, nil
			})
			session, failed, err := client.Open(t.Context(), notes)
			if failed.Occurred() || err != nil {
				t.Fatalf("Open(declared=%t) = %+v, %v; want a session", declared, failed, err)
			}
			if got := session.Changed(); (got != nil) != declared {
				t.Errorf("stdio(listChanged=%t) Changed() != nil is %t; want %t", declared, got != nil, declared)
			}
			session.Close()
			<-ended
		}
	})
}

// Pipeline: MCP session exposes UTF-8 bounded InitializeResult instructions and ReadOnlyHint definitions
func TestPipelineMCPSessionExposesUTF8BoundedInitializeResultInstructionsAndReadOnlyHintDefinitions(t *testing.T) {
	t.Parallel()
	longInstructions := strings.Repeat("П", 1200) // 2400 UTF-8 bytes (> 2048)
	srv := sdk.NewServer(&sdk.Implementation{Name: "hub", Version: "1.0.0"}, &sdk.ServerOptions{
		Instructions: "  " + longInstructions + "  ",
	})
	srv.AddTool(&sdk.Tool{
		Name:        "card_get",
		Description: "Read card",
		InputSchema: json.RawMessage(`{"type":"object"}`),
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
	}, answer)
	srv.AddTool(&sdk.Tool{
		Name:        "card_create",
		Description: "Create card",
		InputSchema: json.RawMessage(`{"type":"object"}`),
	}, answer)

	handler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return srv }, &sdk.StreamableHTTPOptions{Stateless: true})
	client := newClient(t, handlerTransport{t: t, handler: handler}, resultLimit, bodyLimit, discard)
	session, failed, err := client.Open(t.Context(), connectors.Server{URL: "http://hub.test/mcp", Transport: connectors.StreamableHTTP})
	if failed.Occurred() || err != nil {
		t.Fatalf("Open() = %+v, %v; want a session", failed, err)
	}
	defer session.Close()

	instructed, ok := session.(connectors.Instructed)
	if !ok {
		t.Fatal("session does not implement connectors.Instructed")
	}
	gotInst := instructed.Instructions()
	if len(gotInst) == 0 || len(gotInst) > 2048 || !strings.HasPrefix(longInstructions, gotInst) {
		t.Errorf("Instructions() len=%d; want non-empty valid UTF-8 prefix <= 2048 bytes", len(gotInst))
	}

	defs, listFailed, listErr := session.Tools(t.Context())
	if listFailed.Occurred() || listErr != nil || len(defs) != 2 {
		t.Fatalf("Tools() = %+v, %+v, %v; want 2 definitions", defs, listFailed, listErr)
	}
	if defs[0].Name != "card_create" || defs[0].ReadOnly || defs[1].Name != "card_get" || !defs[1].ReadOnly {
		t.Errorf("defs ReadOnly = (%s:%v, %s:%v); want card_create=false, card_get=true",
			defs[0].Name, defs[0].ReadOnly, defs[1].Name, defs[1].ReadOnly)
	}

	shortSrv := sdk.NewServer(&sdk.Implementation{Name: "short", Version: "1.0.0"}, &sdk.ServerOptions{
		Instructions: "  Coordinator rules  ",
	})
	shortClient := newClient(t, handlerTransport{
		t: t, handler: sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return shortSrv }, &sdk.StreamableHTTPOptions{Stateless: true}),
	}, resultLimit, bodyLimit, discard)
	shortSess, shortFailed, shortErr := shortClient.Open(t.Context(), connectors.Server{URL: "http://short.test/mcp", Transport: connectors.StreamableHTTP})
	if shortFailed.Occurred() || shortErr != nil {
		t.Fatalf("Open(short) = %+v, %v", shortFailed, shortErr)
	}
	defer shortSess.Close()
	if shortInst, ok := shortSess.(connectors.Instructed); !ok || shortInst.Instructions() != "Coordinator rules" {
		t.Errorf("short Instructions() = (%v, %+v); want Coordinator rules", ok, shortInst)
	}
}
