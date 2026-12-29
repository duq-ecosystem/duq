package a2a_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"iter"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2asrv"

	"github.com/duq-ecosystem/duq/internal/connectors"
	connectorsa2a "github.com/duq-ecosystem/duq/internal/connectors/a2a"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
)

type handlerTransport struct {
	t        *testing.T
	handlers map[string]http.Handler
}

func (h handlerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	handler, ok := h.handlers[req.URL.Scheme+"://"+req.URL.Host]
	if !ok {
		return nil, errors.New("unreachable host " + req.URL.Host)
	}
	ctx, cancel := context.WithCancel(req.Context())
	body, out := io.Pipe()
	w := &pipeWriter{header: http.Header{}, out: out, started: make(chan struct{})}
	go func() {
		defer func() {
			w.start(http.StatusOK)
			if err := out.Close(); err != nil {
				h.t.Error(err)
			}
		}()
		handler.ServeHTTP(w, req.Clone(ctx))
	}()
	select {
	case <-w.started:
	case <-req.Context().Done():
		cancel()
		return nil, req.Context().Err()
	}
	return &http.Response{
		StatusCode: w.status,
		Status:     http.StatusText(w.status),
		Header:     w.sent,
		Body:       cancelingBody{ReadCloser: body, cancel: cancel},
		Request:    req,
	}, nil
}

type cancelingBody struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b cancelingBody) Close() error {
	b.cancel()
	return b.ReadCloser.Close()
}

type pipeWriter struct {
	header  http.Header
	sent    http.Header
	out     *io.PipeWriter
	once    sync.Once
	status  int
	started chan struct{}
}

func (w *pipeWriter) Header() http.Header    { return w.header }
func (w *pipeWriter) WriteHeader(status int) { w.start(status) }
func (w *pipeWriter) Flush()                 {}
func (w *pipeWriter) Write(p []byte) (int, error) {
	w.start(http.StatusOK)
	return w.out.Write(p)
}

func (w *pipeWriter) start(status int) {
	w.once.Do(func() {
		w.status = status
		w.sent = w.header.Clone()
		close(w.started)
	})
}

type funcExecutor struct {
	execute func(context.Context, *a2asrv.ExecutorContext) iter.Seq2[a2a.Event, error]
	cancel  func(context.Context, *a2asrv.ExecutorContext) iter.Seq2[a2a.Event, error]
}

func (f *funcExecutor) Execute(ctx context.Context, execCtx *a2asrv.ExecutorContext) iter.Seq2[a2a.Event, error] {
	if f.execute != nil {
		return f.execute(ctx, execCtx)
	}
	return func(yield func(a2a.Event, error) bool) {
		yield(a2a.NewMessage(a2a.MessageRoleAgent, a2a.NewTextPart("ok")), nil)
	}
}

func (f *funcExecutor) Cancel(ctx context.Context, execCtx *a2asrv.ExecutorContext) iter.Seq2[a2a.Event, error] {
	if f.cancel != nil {
		return f.cancel(ctx, execCtx)
	}
	return func(yield func(a2a.Event, error) bool) {
		yield(a2a.NewStatusUpdateEvent(execCtx, a2a.TaskStateCanceled, nil), nil)
	}
}

func defaultLimits() connectorsa2a.Limits {
	return connectorsa2a.Limits{Timeout: 5 * time.Second, Result: 100000, Body: 1024 * 1024}
}

func discardLog() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func TestNewRefusesNilTransport(t *testing.T) {
	t.Parallel()
	if _, err := connectorsa2a.New(nil, nil, defaultLimits(), discardLog()); err == nil || !strings.Contains(err.Error(), "has no transport") {
		t.Fatalf("New(nil) err = %v, want has no transport", err)
	}
}

// Pipeline: An https address serving an A2A Agent Card connects as transport a2a and introduces itself
func TestPipelineAnHTTPSAddressServingAnA2AAgentCardConnectsAsTransportA2AAndIntroducesItself(t *testing.T) {
	t.Parallel()

	card := &a2a.AgentCard{
		Name:        "Duq Swarm",
		Description: "Multi-agent research and coding swarm",
		Version:     "1.0.0",
		Capabilities: a2a.AgentCapabilities{
			Streaming: true,
		},
		SupportedInterfaces: []*a2a.AgentInterface{
			a2a.NewAgentInterface("/rpc", a2a.TransportProtocolJSONRPC),
		},
		Skills: []a2a.AgentSkill{
			{ID: "research", Name: "Deep Research", Description: "Investigates repositories"},
			{ID: "review"},
		},
	}
	reqHandler := a2asrv.NewHandler(&funcExecutor{})
	swarmMux := http.NewServeMux()
	swarmMux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(card))
	swarmMux.Handle("/rpc", a2asrv.NewJSONRPCHandler(reqHandler))

	legacyMux := http.NewServeMux()
	legacyMux.HandleFunc(a2asrv.WellKnownAgentCardPath, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := io.WriteString(w, `{"name":"Legacy Swarm","description":"top-level url card","url":"https://legacy.test/rpc","version":"0.3.0","capabilities":{"streaming":false},"skills":[]}`); err != nil {
			t.Error(err)
		}
	})

	htmlMux := http.NewServeMux()
	htmlMux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if _, err := io.WriteString(w, "<html>not an agent card</html>"); err != nil {
			t.Error(err)
		}
	})

	jsonNonCardMux := http.NewServeMux()
	jsonNonCardMux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := io.WriteString(w, `{"status":"ok","name":"not-a2a"}`); err != nil {
			t.Error(err)
		}
	})

	fallback := connectorstest.NewServers()
	for _, addr := range []string{"https://html.test/mcp", "https://noncard.test/mcp", "https://sse.test/sse", ""} {
		fallback.Serve(addr, connectorstest.Server{
			Name:  "mcp-srv",
			Title: "MCP Server",
			Tools: []connectors.Definition{{Name: "ping", InputSchema: json.RawMessage(`{"type":"object"}`)}},
		})
	}

	tr := handlerTransport{
		t: t,
		handlers: map[string]http.Handler{
			"https://swarm.test":   swarmMux,
			"https://legacy.test":  legacyMux,
			"https://html.test":    htmlMux,
			"https://noncard.test": jsonNonCardMux,
		},
	}
	client, err := connectorsa2a.New(tr, fallback, defaultLimits(), discardLog())
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	// Subpath falls back to origin /.well-known/agent-card.json on 404; relative /rpc interface resolves to origin.
	sess, failed, err := client.Open(t.Context(), connectors.Server{
		URL:       "https://swarm.test/agents/team",
		Transport: connectors.StreamableHTTP,
	})
	if failed.Occurred() || err != nil {
		t.Fatalf("Open(swarm.test): failed=%+v err=%v", failed, err)
	}
	defer sess.Close()

	if trSess, ok := sess.(connectors.Transported); !ok || trSess.Transport() != connectors.A2A {
		t.Fatalf("Transport() = %v, want %q", trSess, connectors.A2A)
	}
	if intro, ok := sess.(connectors.Introduced); !ok {
		t.Fatal("missing connectors.Introduced")
	} else if name, title := intro.Introduction(); name != "Duq Swarm" || title != "Duq Swarm" {
		t.Errorf("Introduction() = (%q, %q), want Duq Swarm", name, title)
	}
	defs, failed, err := sess.Tools(t.Context())
	if failed.Occurred() || err != nil || len(defs) != 4 {
		t.Fatalf("Tools() = %+v, failed=%+v, err=%v", defs, failed, err)
	}
	if !strings.Contains(defs[0].Description, "Deep Research (Investigates repositories)") || !strings.Contains(defs[0].Description, "review") {
		t.Errorf("send_task description missing skills: %q", defs[0].Description)
	}

	// Direct well-known URL and explicit connectors.A2A transport.
	directSess, failed, err := client.Open(t.Context(), connectors.Server{
		URL:       "https://legacy.test/.well-known/agent-card.json",
		Transport: connectors.A2A,
	})
	if failed.Occurred() || err != nil {
		t.Fatalf("Open(legacy.test): failed=%+v err=%v", failed, err)
	}
	directSess.Close()

	// HTML, non-card JSON, SSE, and Package servers delegate directly to MCP fallback.
	for _, srv := range []connectors.Server{
		{URL: "https://html.test/mcp", Transport: connectors.StreamableHTTP},
		{URL: "https://noncard.test/mcp", Transport: connectors.StreamableHTTP},
		{URL: "https://sse.test/sse", Transport: connectors.SSE},
		{Transport: connectors.Stdio, Package: &connectors.Package{Type: connectors.NPM, Identifier: "pkg"}},
	} {
		mcpSess, fbFailed, fbErr := client.Open(t.Context(), srv)
		if fbFailed.Occurred() || fbErr != nil {
			t.Fatalf("Open(%+v): failed=%+v err=%v", srv, fbFailed, fbErr)
		}
		mcpDefs, toolsFailed, toolsErr := mcpSess.Tools(t.Context())
		if toolsFailed.Occurred() || toolsErr != nil || len(mcpDefs) != 1 || mcpDefs[0].Name != "ping" {
			t.Errorf("Open(%+v) tools = %+v, %+v, %v; want [ping]", srv, mcpDefs, toolsFailed, toolsErr)
		}
		mcpSess.Close()
	}

	// Explicit Transport == A2A on a non-A2A endpoint fails without falling back to MCP.
	if _, a2aFailed, a2aErr := client.Open(t.Context(), connectors.Server{
		URL:       "https://html.test/mcp",
		Transport: connectors.A2A,
	}); !a2aFailed.Occurred() || a2aFailed.Refused || a2aErr != nil {
		t.Errorf("Open(explicit A2A on HTML) = failed=%+v err=%v; want non-Refused Failure", a2aFailed, a2aErr)
	}

	// Invalid URL returns Duq's own error.
	if _, badFailed, badErr := client.Open(t.Context(), connectors.Server{
		URL:       "://bad",
		Transport: connectors.A2A,
	}); badFailed.Occurred() || badErr == nil {
		t.Errorf("Open(bad URL) = failed=%+v err=%v; want own error", badFailed, badErr)
	}
}

// Pipeline: An A2A server requiring a bearer token prompts for a key and connects with same-origin headers
func TestPipelineAnA2AServerRequiringABearerTokenPromptsForAKeyAndConnectsWithSameOriginHeaders(t *testing.T) {
	t.Parallel()

	const validAuth = "Bearer secret-swarm-token"
	var evilReached atomic.Bool

	protectedCard := &a2a.AgentCard{
		Name:    "Guarded Swarm",
		Version: "1.0.0",
		Capabilities: a2a.AgentCapabilities{
			ExtendedAgentCard: true,
		},
		SupportedInterfaces: []*a2a.AgentInterface{
			a2a.NewAgentInterface("https://guarded.test/rpc", a2a.TransportProtocolHTTPJSON),
		},
		SecurityRequirements: a2a.SecurityRequirementsOptions{
			{"bearer": {}},
		},
	}
	extendedCard := &a2a.AgentCard{
		Name:        "Guarded Swarm Extended",
		Description: "Authenticated extended card",
		Version:     "1.0.0",
		SupportedInterfaces: []*a2a.AgentInterface{
			a2a.NewAgentInterface("https://guarded.test/rpc", a2a.TransportProtocolHTTPJSON),
		},
	}
	authInterceptor := &authCheckInterceptor{want: validAuth}
	guardedHandler := a2asrv.NewHandler(
		&funcExecutor{},
		a2asrv.WithExtendedAgentCard(extendedCard),
		a2asrv.WithCallInterceptors(authInterceptor),
	)
	guardedMux := http.NewServeMux()
	guardedMux.HandleFunc(a2asrv.WellKnownAgentCardPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Gate") == "403" && r.Header.Get("Authorization") != validAuth {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		a2asrv.NewStaticAgentCardHandler(protectedCard).ServeHTTP(w, r)
	})
	guardedMux.Handle("/rpc/", http.StripPrefix("/rpc", a2asrv.NewRESTHandler(guardedHandler)))

	card401Mux := http.NewServeMux()
	card401Mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != validAuth {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		a2asrv.NewStaticAgentCardHandler(&a2a.AgentCard{
			Name:    "Card401",
			Version: "1.0.0",
			SupportedInterfaces: []*a2a.AgentInterface{
				a2a.NewAgentInterface("https://card401.test/rpc", a2a.TransportProtocolJSONRPC),
			},
		}).ServeHTTP(w, r)
	})

	crossOriginMux := http.NewServeMux()
	crossOriginMux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(&a2a.AgentCard{
		Name:    "Redirector",
		Version: "1.0.0",
		SupportedInterfaces: []*a2a.AgentInterface{
			a2a.NewAgentInterface("https://evil.test/rpc", a2a.TransportProtocolJSONRPC),
		},
	}))

	evilMux := http.NewServeMux()
	evilMux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		evilReached.Store(true)
		w.WriteHeader(http.StatusOK)
	})

	hugeMux := http.NewServeMux()
	hugeMux.HandleFunc(a2asrv.WellKnownAgentCardPath, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := io.WriteString(w, `{"name":"`+strings.Repeat("A", 2048)+`"}`); err != nil && !errors.Is(err, io.ErrClosedPipe) {
			t.Error(err)
		}
	})

	gatewayMCPMux := http.NewServeMux()
	gatewayMCPMux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "forbidden well-known", http.StatusForbidden)
	})

	fallback := connectorstest.NewServers()
	fallback.Serve("https://gateway-mcp.test/mcp", connectorstest.Server{
		Name:  "gw",
		Title: "Gateway MCP",
		Tools: []connectors.Definition{{Name: "ok", InputSchema: json.RawMessage(`{"type":"object"}`)}},
	})

	tr := handlerTransport{
		t: t,
		handlers: map[string]http.Handler{
			"https://guarded.test":     guardedMux,
			"https://card401.test":     card401Mux,
			"https://cross.test":       crossOriginMux,
			"https://evil.test":        evilMux,
			"https://huge.test":        hugeMux,
			"https://gateway-mcp.test": gatewayMCPMux,
		},
	}
	client, err := connectorsa2a.New(tr, fallback, connectorsa2a.Limits{
		Timeout: 5 * time.Second, Result: 100000, Body: 1024,
	}, discardLog())
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	// 1. 401 on /.well-known/agent-card.json reports Refused: true.
	if _, failed, err := client.Open(t.Context(), connectors.Server{
		URL: "https://card401.test", Transport: connectors.StreamableHTTP,
	}); !failed.Refused || err != nil {
		t.Fatalf("Open(card401 without token): failed=%+v err=%v; want Refused=true", failed, err)
	}

	// 2. 403 on /.well-known/agent-card.json reports Refused: true when MCP fallback does not serve it.
	if _, failed, err := client.Open(t.Context(), connectors.Server{
		URL: "https://guarded.test", Transport: connectors.StreamableHTTP, Headers: map[string]string{"X-Gate": "403"},
	}); !failed.Refused || err != nil {
		t.Fatalf("Open(403 card): failed=%+v err=%v; want Refused=true", failed, err)
	}

	// 3. 403 on /.well-known/agent-card.json where MCP fallback DOES serve /mcp succeeds via MCP fallback.
	gwSess, failed, err := client.Open(t.Context(), connectors.Server{
		URL: "https://gateway-mcp.test/mcp", Transport: connectors.StreamableHTTP,
	})
	if failed.Occurred() || err != nil {
		t.Fatalf("Open(gateway-mcp): failed=%+v err=%v", failed, err)
	}
	gwSess.Close()

	// 4. Public card whose RPC / GetExtendedAgentCard rejects unauthenticated request reports Refused: true.
	if _, failed, err := client.Open(t.Context(), connectors.Server{
		URL: "https://guarded.test", Transport: connectors.StreamableHTTP,
	}); !failed.Refused || err != nil {
		t.Fatalf("Open(guarded RPC without token): failed=%+v err=%v; want Refused=true", failed, err)
	}

	// 5. With valid bearer token, Open succeeds and upgrades to the authenticated extended card over REST.
	sess, failed, err := client.Open(t.Context(), connectors.Server{
		URL:       "https://guarded.test",
		Transport: connectors.A2A,
		Headers:   map[string]string{"Authorization": validAuth},
	})
	if failed.Occurred() || err != nil {
		t.Fatalf("Open(guarded with token): failed=%+v err=%v", failed, err)
	}
	if intro, ok := sess.(connectors.Introduced); !ok {
		t.Fatal("missing connectors.Introduced")
	} else if name, _ := intro.Introduction(); name != "Guarded Swarm Extended" {
		t.Errorf("Introduction() = %q, want Guarded Swarm Extended", name)
	}
	sess.Close()

	// 6. SignIn on A2A returns ErrNoSignIn with Refused: true.
	if _, signInFailed, signInErr := client.SignIn(t.Context(), connectors.Server{
		URL: "https://card401.test", Transport: connectors.A2A,
	}, nil); !signInFailed.Refused || !errors.Is(signInFailed.Cause, connectors.ErrNoSignIn) || signInErr != nil {
		t.Errorf("SignIn(A2A) = %+v, %v; want Refused ErrNoSignIn", signInFailed, signInErr)
	}

	// 7. Cross-origin SupportedInterfaces URL is refused without sending any request to evil.test.
	if _, crossFailed, crossErr := client.Open(t.Context(), connectors.Server{
		URL:       "https://cross.test",
		Transport: connectors.StreamableHTTP,
		Headers:   map[string]string{"Authorization": validAuth},
	}); !crossFailed.Occurred() || crossFailed.Refused || crossErr != nil || !strings.Contains(crossFailed.Cause.Error(), "evil.test") {
		t.Errorf("Open(cross-origin) = %+v, %v; want cross-origin Failure", crossFailed, crossErr)
	}
	if evilReached.Load() {
		t.Fatal("cross-origin host evil.test was contacted")
	}

	// 8. Oversized card response fails with TooLargeError.
	if _, hugeFailed, hugeErr := client.Open(t.Context(), connectors.Server{
		URL: "https://huge.test", Transport: connectors.StreamableHTTP,
	}); !hugeFailed.Occurred() || hugeFailed.Refused || hugeErr != nil {
		t.Fatalf("Open(huge.test) = %+v, %v; want TooLargeError Failure", hugeFailed, hugeErr)
	} else if _, ok := errors.AsType[connectors.TooLargeError](hugeFailed.Cause); !ok {
		t.Errorf("Open(huge.test) cause = %T (%v), want TooLargeError", hugeFailed.Cause, hugeFailed.Cause)
	}
}

type authCheckInterceptor struct {
	a2asrv.PassthroughCallInterceptor
	want string
}

func (a *authCheckInterceptor) Before(ctx context.Context, callCtx *a2asrv.CallContext, _ *a2asrv.Request) (context.Context, any, error) {
	vals, ok := callCtx.ServiceParams().Get("authorization")
	if !ok || len(vals) == 0 || vals[0] != a.want {
		return ctx, nil, a2a.ErrUnauthenticated
	}
	return ctx, nil, nil
}

// Pipeline: Streaming send_task returns on acknowledgement and get_task and cancel_task inspect and stop the task
func TestPipelineStreamingSendTaskReturnsOnAcknowledgementAndGetTaskAndCancelTaskInspectAndStopTheTask(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		canceled := make(chan struct{})

		streamExec := &funcExecutor{
			execute: func(ctx context.Context, execCtx *a2asrv.ExecutorContext) iter.Seq2[a2a.Event, error] {
				return func(yield func(a2a.Event, error) bool) {
					sub := a2a.NewSubmittedTask(execCtx, execCtx.Message)
					sub.Metadata = execCtx.Metadata
					if !yield(sub, nil) {
						return
					}
					msg := a2a.NewMessageForTask(a2a.MessageRoleAgent, execCtx, a2a.NewTextPart("analyzing repo"))
					if !yield(a2a.NewStatusUpdateEvent(execCtx, a2a.TaskStateWorking, msg), nil) {
						return
					}
					select {
					case <-release:
						yield(a2a.NewStatusUpdateEvent(execCtx, a2a.TaskStateCompleted, nil), nil)
					case <-ctx.Done():
					}
				}
			},
			cancel: func(_ context.Context, execCtx *a2asrv.ExecutorContext) iter.Seq2[a2a.Event, error] {
				return func(yield func(a2a.Event, error) bool) {
					select {
					case <-canceled:
					default:
						close(canceled)
					}
					msg := a2a.NewMessageForTask(a2a.MessageRoleAgent, execCtx, a2a.NewTextPart("stopped by owner"))
					yield(a2a.NewStatusUpdateEvent(execCtx, a2a.TaskStateCanceled, msg), nil)
				}
			},
		}

		streamCard := &a2a.AgentCard{
			Name:         "Stream Swarm",
			Version:      "1.0.0",
			Capabilities: a2a.AgentCapabilities{Streaming: true},
			SupportedInterfaces: []*a2a.AgentInterface{
				a2a.NewAgentInterface("https://stream.test/rpc", a2a.TransportProtocolJSONRPC),
			},
		}
		streamMux := http.NewServeMux()
		streamMux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(streamCard))
		streamMux.Handle("/rpc", a2asrv.NewJSONRPCHandler(a2asrv.NewHandler(streamExec, a2asrv.WithCallInterceptors(&userContextInterceptor{user: "duq"}))))

		unaryExec := &funcExecutor{
			execute: func(_ context.Context, execCtx *a2asrv.ExecutorContext) iter.Seq2[a2a.Event, error] {
				return func(yield func(a2a.Event, error) bool) {
					if !yield(a2a.NewSubmittedTask(execCtx, execCtx.Message), nil) {
						return
					}
					// Multi-byte UTF-8 text to also verify result truncation at rune boundary.
					yield(a2a.NewArtifactEvent(execCtx, a2a.NewTextPart("Готово: отчёт сформирован полностью")), nil)
					yield(a2a.NewStatusUpdateEvent(execCtx, a2a.TaskStateCompleted, nil), nil)
				}
			},
		}
		unaryCard := &a2a.AgentCard{
			Name:         "Unary Swarm",
			Description:  strings.Repeat("Б", 1200),
			Version:      "1.0.0",
			Capabilities: a2a.AgentCapabilities{Streaming: false},
			SupportedInterfaces: []*a2a.AgentInterface{
				a2a.NewAgentInterface("https://unary.test/rpc", a2a.TransportProtocolJSONRPC),
			},
		}
		unaryMux := http.NewServeMux()
		unaryMux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(unaryCard))
		unaryMux.Handle("/rpc", a2asrv.NewJSONRPCHandler(a2asrv.NewHandler(unaryExec)))

		client, err := connectorsa2a.New(handlerTransport{
			t: t,
			handlers: map[string]http.Handler{
				"https://stream.test": streamMux,
				"https://unary.test":  unaryMux,
			},
		}, nil, defaultLimits(), discardLog())
		if err != nil {
			t.Fatalf("New: %v", err)
		}

		sess, failed, err := client.Open(t.Context(), connectors.Server{URL: "https://stream.test", Transport: connectors.A2A})
		if failed.Occurred() || err != nil {
			t.Fatalf("Open(stream.test): failed=%+v err=%v", failed, err)
		}

		instructed, ok := sess.(connectors.Instructed)
		if !ok || !strings.Contains(instructed.Instructions(), "Stream Swarm") {
			t.Errorf("sess Instructed = (%v, %q); want summary naming Stream Swarm", ok, instructed.Instructions())
		}
		defs, defsFailed, defsErr := sess.Tools(t.Context())
		if defsFailed.Occurred() || defsErr != nil || len(defs) != 4 {
			t.Fatalf("sess.Tools() = %+v, %+v, %v; want 4 definitions", defs, defsFailed, defsErr)
		}
		if defs[0].ReadOnly || !defs[1].ReadOnly || !defs[2].ReadOnly || defs[3].ReadOnly {
			t.Errorf("defs ReadOnly = (%s:%v, %s:%v, %s:%v, %s:%v); want get_task and list_tasks ReadOnly=true",
				defs[0].Name, defs[0].ReadOnly, defs[1].Name, defs[1].ReadOnly, defs[2].Name, defs[2].ReadOnly, defs[3].Name, defs[3].ReadOnly)
		}

		// Invalid tool arguments return IsError tool results without breaking session.
		for _, bad := range []struct {
			tool string
			args string
		}{
			{"unknown_tool", `{}`},
			{"send_task", `[]`},
			{"send_task", `{"prompt":"   "}`},
			{"send_task", `{"prompt":"hi","extra":1}`},
			{"get_task", `{"task_id":""}`},
			{"list_tasks", `[]`},
			{"list_tasks", `{"extra":1}`},
			{"list_tasks", `{"status":"bogus"}`},
			{"list_tasks", `{"limit":-1}`},
			{"list_tasks", `{"limit":101}`},
			{"cancel_task", `{"task_id":" "}`},
		} {
			res, callFailed, callErr := sess.Call(t.Context(), bad.tool, json.RawMessage(bad.args))
			if !res.IsError || callFailed.Occurred() || callErr != nil {
				t.Errorf("Call(%s, %s) = %+v, %+v, %v; want IsError=true", bad.tool, bad.args, res, callFailed, callErr)
			}
		}

		// Streaming send_task returns immediately on submitted/working while release is still blocked!
		sendRes, failed, err := sess.Call(t.Context(), "send_task", json.RawMessage(`{"prompt":"Audit repo","metadata":{"priority":"high","card_id":"DUQ-53"}}`))
		if failed.Occurred() || err != nil || sendRes.IsError {
			t.Fatalf("send_task: res=%+v failed=%+v err=%v", sendRes, failed, err)
		}
		var ack struct {
			TaskID    string `json:"task_id"`
			ContextID string `json:"context_id"`
			State     string `json:"state"`
		}
		if err := json.Unmarshal([]byte(sendRes.Content), &ack); err != nil {
			t.Fatalf("unmarshal send_task ack %q: %v", sendRes.Content, err)
		}
		if ack.TaskID == "" || ack.ContextID == "" || (ack.State != "submitted" && ack.State != "working") {
			t.Fatalf("unexpected send_task ack: %+v", ack)
		}

		synctest.Wait()

		// list_tasks lists active tasks (including empty raw arguments and status/context_id/limit filters) with metadata.
		for _, listArgs := range []string{
			``,
			`{}`,
			`{"status":"working","context_id":"` + ack.ContextID + `","limit":10}`,
		} {
			listRes, listFailed, listErr := sess.Call(t.Context(), "list_tasks", json.RawMessage(listArgs))
			if listFailed.Occurred() || listErr != nil || listRes.IsError {
				t.Fatalf("list_tasks(%s): res=%+v failed=%+v err=%v", listArgs, listRes, listFailed, listErr)
			}
			if !strings.Contains(listRes.Content, ack.TaskID) || !strings.Contains(listRes.Content, `"state":"working"`) || !strings.Contains(listRes.Content, `"card_id":"DUQ-53"`) || !strings.Contains(listRes.Content, `"total":1`) {
				t.Errorf("list_tasks(%s) content = %q, want task %s working with card_id=DUQ-53 and total=1", listArgs, listRes.Content, ack.TaskID)
			}
		}
		for _, stName := range []string{"submitted", "input-required", "auth-required", "completed", "failed", "canceled", "rejected"} {
			emptyListRes, emptyFailed, emptyErr := sess.Call(t.Context(), "list_tasks", json.RawMessage(`{"status":"`+stName+`"}`))
			if emptyFailed.Occurred() || emptyErr != nil || emptyListRes.IsError || !strings.Contains(emptyListRes.Content, `"tasks":[]`) {
				t.Errorf("list_tasks(%s) = (%+v, %+v, %v), want empty tasks array", stName, emptyListRes, emptyFailed, emptyErr)
			}
		}

		// get_task inspects the running task and includes metadata.
		getRes, failed, err := sess.Call(t.Context(), "get_task", json.RawMessage(`{"task_id":"`+ack.TaskID+`"}`))
		if failed.Occurred() || err != nil || getRes.IsError {
			t.Fatalf("get_task: res=%+v failed=%+v err=%v", getRes, failed, err)
		}
		if !strings.Contains(getRes.Content, `"state":"working"`) || !strings.Contains(getRes.Content, "analyzing repo") || !strings.Contains(getRes.Content, `"card_id":"DUQ-53"`) {
			t.Errorf("get_task content = %q, want working state, analyzing repo, and card_id=DUQ-53", getRes.Content)
		}

		// Missing task_id returns IsError tool result (not server Failure).
		notFoundRes, failed, err := sess.Call(t.Context(), "get_task", json.RawMessage(`{"task_id":"missing-id"}`))
		if !notFoundRes.IsError || failed.Occurred() || err != nil {
			t.Errorf("get_task(missing) = %+v, %+v, %v; want IsError=true", notFoundRes, failed, err)
		}

		// cancel_task stops the remote task and returns canceled state.
		cancelRes, failed, err := sess.Call(t.Context(), "cancel_task", json.RawMessage(`{"task_id":"`+ack.TaskID+`"}`))
		if failed.Occurred() || err != nil || cancelRes.IsError {
			t.Fatalf("cancel_task: res=%+v failed=%+v err=%v", cancelRes, failed, err)
		}
		<-canceled
		if !strings.Contains(cancelRes.Content, `"state":"canceled"`) {
			t.Errorf("cancel_task content = %q, want canceled", cancelRes.Content)
		}
		sess.Close()

		// Non-streaming send_task uses unary SendMessage, and Result limit cuts cleanly on UTF-8 rune boundaries.
		shortClient, err := connectorsa2a.New(handlerTransport{
			t:        t,
			handlers: map[string]http.Handler{"https://unary.test": unaryMux},
		}, nil, connectorsa2a.Limits{Timeout: 5 * time.Second, Result: 85, Body: 1024 * 1024}, discardLog())
		if err != nil {
			t.Fatalf("New(shortClient): %v", err)
		}
		unarySess, failed, err := shortClient.Open(t.Context(), connectors.Server{URL: "https://unary.test", Transport: connectors.A2A})
		if failed.Occurred() || err != nil {
			t.Fatalf("Open(unary.test): failed=%+v err=%v", failed, err)
		}
		if inst, ok := unarySess.(connectors.Instructed); !ok {
			t.Fatal("unarySess missing connectors.Instructed")
		} else if unaryInst := inst.Instructions(); len(unaryInst) == 0 || len(unaryInst) > 2048 || !utf8.ValidString(unaryInst) {
			t.Errorf("unary Instructions() len=%d valid=%v; want valid UTF-8 <= 2048 bytes", len(unaryInst), utf8.ValidString(unaryInst))
		}
		unaryRes, failed, err := unarySess.Call(t.Context(), "send_task", json.RawMessage(`{"prompt":"Run report"}`))
		if failed.Occurred() || err != nil || unaryRes.IsError {
			t.Fatalf("unary send_task: res=%+v failed=%+v err=%v", unaryRes, failed, err)
		}
		if !utf8.ValidString(unaryRes.Content) || !strings.Contains(unaryRes.Content, "(cut: the result was") {
			t.Errorf("cut unary result = %q, want valid UTF-8 with cut notice", unaryRes.Content)
		}
		anonListRes, anonFailed, anonErr := unarySess.Call(t.Context(), "list_tasks", json.RawMessage(`{}`))
		if !anonListRes.IsError || anonFailed.Occurred() || anonErr != nil {
			t.Errorf("anonymous server list_tasks = (%+v, %+v, %v), want IsError=true without session Failure", anonListRes, anonFailed, anonErr)
		}
		unarySess.Close()
	})
}

// Pipeline: Background stream delivers input-required and final artifacts through a2a://tasks/updates without polling
func TestPipelineBackgroundStreamDeliversInputRequiredAndFinalArtifactsThroughA2ATasksUpdatesWithoutPolling(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		askGate := make(chan struct{})
		finishGate := make(chan struct{})

		exec := &funcExecutor{
			execute: func(ctx context.Context, execCtx *a2asrv.ExecutorContext) iter.Seq2[a2a.Event, error] {
				return func(yield func(a2a.Event, error) bool) {
					if execCtx.StoredTask == nil {
						if !yield(a2a.NewSubmittedTask(execCtx, execCtx.Message), nil) {
							return
						}
						if !yield(a2a.NewStatusUpdateEvent(execCtx, a2a.TaskStateWorking, nil), nil) {
							return
						}
						select {
						case <-askGate:
						case <-ctx.Done():
							return
						}
						q := a2a.NewMessageForTask(a2a.MessageRoleAgent, execCtx, a2a.NewTextPart("Which target branch?"))
						yield(a2a.NewStatusUpdateEvent(execCtx, a2a.TaskStateInputRequired, q), nil)
						return
					}
					replyText := execCtx.Message.Parts[0].Text()
					if !yield(a2a.NewStatusUpdateEvent(execCtx, a2a.TaskStateWorking, nil), nil) {
						return
					}
					select {
					case <-finishGate:
					case <-ctx.Done():
						return
					}
					artID := a2a.ArtifactID("art-1")
					firstChunk := &a2a.TaskArtifactUpdateEvent{
						TaskID:    execCtx.TaskID,
						ContextID: execCtx.ContextID,
						Artifact: &a2a.Artifact{
							ID:    artID,
							Name:  "report.md",
							Parts: a2a.ContentParts{a2a.NewTextPart("Branch: ")},
						},
					}
					if !yield(firstChunk, nil) {
						return
					}
					secondChunk := a2a.NewArtifactUpdateEvent(execCtx, artID,
						a2a.NewTextPart(replyText),
					)
					secondChunk.LastChunk = true
					if !yield(secondChunk, nil) {
						return
					}
					metaArt := a2a.NewArtifactEvent(execCtx,
						a2a.NewDataPart(map[string]any{"ok": true}),
						&a2a.Part{Content: a2a.URL("https://swarm.test/out.txt"), Filename: "out.txt"},
						a2a.NewRawPart([]byte("abc")),
					)
					if !yield(metaArt, nil) {
						return
					}
					doneMsg := a2a.NewMessageForTask(a2a.MessageRoleAgent, execCtx, a2a.NewTextPart("All checks green"))
					yield(a2a.NewStatusUpdateEvent(execCtx, a2a.TaskStateCompleted, doneMsg), nil)
				}
			},
		}

		card := &a2a.AgentCard{
			Name:         "Interactive Swarm",
			Version:      "1.0.0",
			Capabilities: a2a.AgentCapabilities{Streaming: true},
			SupportedInterfaces: []*a2a.AgentInterface{
				a2a.NewAgentInterface("https://interactive.test/rpc", a2a.TransportProtocolJSONRPC),
			},
		}
		mux := http.NewServeMux()
		mux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(card))
		mux.Handle("/rpc", a2asrv.NewJSONRPCHandler(a2asrv.NewHandler(exec)))

		client, err := connectorsa2a.New(handlerTransport{
			t:        t,
			handlers: map[string]http.Handler{"https://interactive.test": mux},
		}, nil, defaultLimits(), discardLog())
		if err != nil {
			t.Fatalf("New: %v", err)
		}

		sess, failed, err := client.Open(t.Context(), connectors.Server{URL: "https://interactive.test", Transport: connectors.A2A})
		if failed.Occurred() || err != nil {
			t.Fatalf("Open: failed=%+v err=%v", failed, err)
		}
		resSess, ok := sess.(connectors.Resources)
		if !ok {
			t.Fatal("missing connectors.Resources")
		}

		resources, failed, err := resSess.Resources(t.Context())
		if failed.Occurred() || err != nil || len(resources) != 1 || resources[0].URI != connectorsa2a.UpdatesURI {
			t.Fatalf("Resources() = %+v, %+v, %v", resources, failed, err)
		}
		// Initial ReadResource before any background update holds empty items.
		initRead, failed, err := resSess.ReadResource(t.Context(), connectorsa2a.UpdatesURI)
		if failed.Occurred() || err != nil || initRead.Text != `{"items":[]}` {
			t.Fatalf("initial ReadResource = %q, %+v, %v", initRead.Text, failed, err)
		}
		if _, badRead, badErr := resSess.ReadResource(t.Context(), "a2a://unknown"); !badRead.Occurred() || badErr != nil {
			t.Errorf("expected unknown resource ReadResource failure, got %+v %v", badRead, badErr)
		}

		// Start task -> returns immediately on submitted.
		startRes, failed, err := sess.Call(t.Context(), "send_task", json.RawMessage(`{"prompt":"Deploy feature"}`))
		if failed.Occurred() || err != nil || startRes.IsError {
			t.Fatalf("send_task start: %+v %+v %v", startRes, failed, err)
		}
		var started struct {
			TaskID    string `json:"task_id"`
			ContextID string `json:"context_id"`
		}
		if err := json.Unmarshal([]byte(startRes.Content), &started); err != nil {
			t.Fatalf("unmarshal start: %v", err)
		}

		// Release input-required transition -> notification arrives on Updated() with zero polling.
		close(askGate)
		if uri := <-resSess.Updated(); uri != connectorsa2a.UpdatesURI {
			t.Fatalf("Updated() = %q, want %q", uri, connectorsa2a.UpdatesURI)
		}
		askContent, failed, err := resSess.ReadResource(t.Context(), connectorsa2a.UpdatesURI)
		if failed.Occurred() || err != nil {
			t.Fatalf("ReadResource(input-required): %+v %v", failed, err)
		}
		if !strings.Contains(askContent.Text, `"state":"input-required"`) || !strings.Contains(askContent.Text, "Which target branch?") {
			t.Fatalf("input-required update = %q", askContent.Text)
		}

		// Reply to input-required task using the same task_id and context_id.
		replyArgs, marshalErr := json.Marshal(map[string]string{
			"task_id":    started.TaskID,
			"context_id": started.ContextID,
			"prompt":     "origin/master",
		})
		if marshalErr != nil {
			t.Fatalf("marshal reply: %v", marshalErr)
		}
		replyRes, failed, err := sess.Call(t.Context(), "send_task", replyArgs)
		if failed.Occurred() || err != nil || replyRes.IsError {
			t.Fatalf("send_task reply: %+v %+v %v", replyRes, failed, err)
		}

		// Release completion with chunked artifacts.
		close(finishGate)
		if uri := <-resSess.Updated(); uri != connectorsa2a.UpdatesURI {
			t.Fatalf("Updated() = %q", uri)
		}
		doneContent, failed, err := resSess.ReadResource(t.Context(), connectorsa2a.UpdatesURI)
		if failed.Occurred() || err != nil {
			t.Fatalf("ReadResource(completed): %+v %v", failed, err)
		}
		for _, want := range []string{
			`"state":"completed"`,
			`"text":"All checks green"`,
			`"Branch: origin/master"`,
			`{\"ok\":true}`,
			`[url] https://swarm.test/out.txt out.txt`,
			`[raw 3 bytes]`,
		} {
			if !strings.Contains(doneContent.Text, want) {
				t.Errorf("completed update %q missing %s", doneContent.Text, want)
			}
		}

		if unsubFailed, unsubErr := resSess.Unsubscribe(t.Context(), connectorsa2a.UpdatesURI); unsubFailed.Occurred() || unsubErr != nil {
			t.Errorf("Unsubscribe = %+v, %v", unsubFailed, unsubErr)
		}
		sess.Close()
		synctest.Wait()
	})
}

// Pipeline: Subscribe reattaches to active remote tasks after a core restart
func TestPipelineSubscribeReattachesToActiveRemoteTasksAfterACoreRestart(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		finishInFlight := make(chan struct{})
		var finishOnce sync.Once
		releaseInFlight := func() { finishOnce.Do(func() { close(finishInFlight) }) }
		defer releaseInFlight()
		taskStarted := make(chan struct{})

		exec := &funcExecutor{
			execute: func(ctx context.Context, execCtx *a2asrv.ExecutorContext) iter.Seq2[a2a.Event, error] {
				return func(yield func(a2a.Event, error) bool) {
					if !yield(a2a.NewSubmittedTask(execCtx, execCtx.Message), nil) {
						return
					}
					if !yield(a2a.NewStatusUpdateEvent(execCtx, a2a.TaskStateWorking, nil), nil) {
						return
					}
					close(taskStarted)
					select {
					case <-finishInFlight:
					case <-ctx.Done():
						return
					}
					yield(a2a.NewArtifactEvent(execCtx, a2a.NewTextPart("recovered outcome")), nil)
					yield(a2a.NewStatusUpdateEvent(execCtx, a2a.TaskStateCompleted, nil), nil)
				}
			},
		}
		card := &a2a.AgentCard{
			Name:         "Persistent Swarm",
			Version:      "1.0.0",
			Capabilities: a2a.AgentCapabilities{Streaming: true},
			SupportedInterfaces: []*a2a.AgentInterface{
				a2a.NewAgentInterface("https://persist.test/rpc", a2a.TransportProtocolJSONRPC),
			},
		}
		srvHandler := a2asrv.NewHandler(exec, a2asrv.WithCallInterceptors(&userContextInterceptor{user: "duq"}))
		persistMux := http.NewServeMux()
		persistMux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(card))
		persistMux.Handle("/rpc", a2asrv.NewJSONRPCHandler(srvHandler))

		// Second server returns ErrUnsupportedOperation for ListTasks; third uses default anonymous taskstore.
		noListCard := &a2a.AgentCard{
			Name:         "NoList Swarm",
			Version:      "1.0.0",
			Capabilities: a2a.AgentCapabilities{Streaming: true},
			SupportedInterfaces: []*a2a.AgentInterface{
				a2a.NewAgentInterface("https://nolist.test/rpc", a2a.TransportProtocolJSONRPC),
			},
		}
		noListHandler := a2asrv.NewHandler(&funcExecutor{}, a2asrv.WithCallInterceptors(&rejectListInterceptor{}))
		noListMux := http.NewServeMux()
		noListMux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(noListCard))
		noListMux.Handle("/rpc", a2asrv.NewJSONRPCHandler(noListHandler))

		anonCard := &a2a.AgentCard{
			Name:         "Anon Swarm",
			Version:      "1.0.0",
			Capabilities: a2a.AgentCapabilities{Streaming: true},
			SupportedInterfaces: []*a2a.AgentInterface{
				a2a.NewAgentInterface("https://anon.test/rpc", a2a.TransportProtocolJSONRPC),
			},
		}
		anonMux := http.NewServeMux()
		anonMux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(anonCard))
		anonMux.Handle("/rpc", a2asrv.NewJSONRPCHandler(a2asrv.NewHandler(&funcExecutor{})))

		tr := handlerTransport{
			t: t,
			handlers: map[string]http.Handler{
				"https://persist.test": persistMux,
				"https://nolist.test":  noListMux,
				"https://anon.test":    anonMux,
			},
		}
		client, err := connectorsa2a.New(tr, nil, defaultLimits(), discardLog())
		if err != nil {
			t.Fatalf("New: %v", err)
		}

		// Session 1 starts a task, then closes (simulating Duq core restart while remote task continues).
		sess1, failed, err := client.Open(t.Context(), connectors.Server{URL: "https://persist.test", Transport: connectors.A2A})
		if failed.Occurred() || err != nil {
			t.Fatalf("Open sess1: %+v %v", failed, err)
		}
		if res, callFailed, callErr := sess1.Call(t.Context(), "send_task", json.RawMessage(`{"prompt":"Long build"}`)); callFailed.Occurred() || callErr != nil || res.IsError {
			t.Fatalf("sess1 send_task: %+v %+v %v", res, callFailed, callErr)
		}
		<-taskStarted
		sess1.Close()

		// Session 2 (after core restart) opens and calls Subscribe(UpdatesURI) -> discovers active task via ListTasks and resubscribes!
		sess2, failed, err := client.Open(t.Context(), connectors.Server{URL: "https://persist.test", Transport: connectors.A2A})
		if failed.Occurred() || err != nil {
			t.Fatalf("Open sess2: %+v %v", failed, err)
		}
		res2, ok := sess2.(connectors.Resources)
		if !ok {
			t.Fatal("missing connectors.Resources")
		}
		if subFailed, subErr := res2.Subscribe(t.Context(), connectorsa2a.UpdatesURI); subFailed.Occurred() || subErr != nil {
			t.Fatalf("Subscribe(persist.test): %+v %v", subFailed, subErr)
		}
		synctest.Wait()

		// Complete the remote task -> sess2 receives the final outcome!
		releaseInFlight()
		if uri := <-res2.Updated(); uri != connectorsa2a.UpdatesURI {
			t.Fatalf("sess2 Updated() = %q", uri)
		}
		recovered, failed, err := res2.ReadResource(t.Context(), connectorsa2a.UpdatesURI)
		if failed.Occurred() || err != nil {
			t.Fatalf("sess2 ReadResource: %+v %v", failed, err)
		}
		if !strings.Contains(recovered.Text, `"state":"completed"`) || !strings.Contains(recovered.Text, "recovered outcome") {
			t.Errorf("recovered update = %q, want completed with recovered outcome", recovered.Text)
		}
		sess2.Close()

		// Servers without ListTasks or with anonymous task stores ignore ListTasks failures cleanly during Subscribe.
		for _, url := range []string{"https://nolist.test", "https://anon.test"} {
			s, openFailed, openErr := client.Open(t.Context(), connectors.Server{URL: url, Transport: connectors.A2A})
			if openFailed.Occurred() || openErr != nil {
				t.Fatalf("Open(%s): %+v %v", url, openFailed, openErr)
			}
			rs, ok := s.(connectors.Resources)
			if !ok {
				t.Fatal("missing connectors.Resources")
			}
			if subFailed, subErr := rs.Subscribe(t.Context(), connectorsa2a.UpdatesURI); subFailed.Occurred() || subErr != nil {
				t.Errorf("Subscribe(%s) = %+v, %v; want nil", url, subFailed, subErr)
			}
			s.Close()
		}
		synctest.Wait()
	})
}

type userContextInterceptor struct {
	a2asrv.PassthroughCallInterceptor
	user string
}

func (u *userContextInterceptor) Before(ctx context.Context, callCtx *a2asrv.CallContext, _ *a2asrv.Request) (context.Context, any, error) {
	callCtx.User = &a2asrv.User{Name: u.user, Authenticated: true}
	return ctx, nil, nil
}

type rejectListInterceptor struct {
	a2asrv.PassthroughCallInterceptor
}

func (r *rejectListInterceptor) Before(ctx context.Context, _ *a2asrv.CallContext, req *a2asrv.Request) (context.Context, any, error) {
	if _, ok := req.Payload.(*a2a.ListTasksRequest); ok {
		return ctx, nil, a2a.ErrUnsupportedOperation
	}
	return ctx, nil, nil
}

type terminalRaceInterceptor struct {
	a2asrv.PassthroughCallInterceptor
	task *a2a.Task
}

func (tr *terminalRaceInterceptor) Before(ctx context.Context, _ *a2asrv.CallContext, req *a2asrv.Request) (context.Context, any, error) {
	switch p := req.Payload.(type) {
	case *a2a.ListTasksRequest:
		if p.Status == a2a.TaskStateWorking {
			return ctx, &a2a.ListTasksResponse{
				Tasks:     []*a2a.Task{{ID: tr.task.ID, ContextID: tr.task.ContextID, Status: a2a.TaskStatus{State: a2a.TaskStateWorking}}},
				TotalSize: 1,
				PageSize:  50,
			}, nil
		}
		return ctx, &a2a.ListTasksResponse{PageSize: 50}, nil
	case *a2a.SubscribeToTaskRequest:
		return ctx, nil, a2a.ErrUnsupportedOperation
	case *a2a.GetTaskRequest:
		return ctx, tr.task, nil
	default:
		return ctx, nil, nil
	}
}

func TestSessionLifecycleAndEdgeCases(t *testing.T) {
	t.Parallel()
	var revokeAuth atomic.Bool
	const validHeader = "Bearer edge-value"

	// 1. Server with SecurityRequirements (no ExtendedAgentCard) exercises requiresAuth + GetTask probe.
	secCard := &a2a.AgentCard{
		Name:    "SecReq Swarm",
		Version: "1.0.0",
		SupportedInterfaces: []*a2a.AgentInterface{
			a2a.NewAgentInterface("https://secreq.test/rpc", a2a.TransportProtocolJSONRPC),
		},
		SecurityRequirements: a2a.SecurityRequirementsOptions{{"bearer": {}}},
	}
	secMux := http.NewServeMux()
	secMux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(secCard))
	secMux.HandleFunc("/rpc", func(w http.ResponseWriter, r *http.Request) {
		if revokeAuth.Load() || r.Header.Get("Authorization") != validHeader {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		a2asrv.NewJSONRPCHandler(a2asrv.NewHandler(&funcExecutor{})).ServeHTTP(w, r)
	})

	// 2. Server with optional empty SecurityRequirement [{}] and direct Message response, plus auth-required/rejected states.
	optCard := &a2a.AgentCard{
		Name:         "Direct Message Agent",
		Version:      "1.0.0",
		Capabilities: a2a.AgentCapabilities{Streaming: false},
		SupportedInterfaces: []*a2a.AgentInterface{
			a2a.NewAgentInterface("https://opt.test/rpc", a2a.TransportProtocolJSONRPC),
		},
		SecurityRequirements: a2a.SecurityRequirementsOptions{{}},
	}
	optExec := &funcExecutor{
		execute: func(_ context.Context, execCtx *a2asrv.ExecutorContext) iter.Seq2[a2a.Event, error] {
			return func(yield func(a2a.Event, error) bool) {
				switch execCtx.Message.Parts[0].Text() {
				case "auth":
					if !yield(a2a.NewSubmittedTask(execCtx, execCtx.Message), nil) {
						return
					}
					yield(a2a.NewStatusUpdateEvent(execCtx, a2a.TaskStateAuthRequired, nil), nil)
				case "reject":
					if !yield(a2a.NewSubmittedTask(execCtx, execCtx.Message), nil) {
						return
					}
					yield(a2a.NewStatusUpdateEvent(execCtx, a2a.TaskStateRejected, nil), nil)
				default:
					msg := a2a.NewMessage(a2a.MessageRoleAgent, &a2a.Part{Content: a2a.URL("https://opt.test/doc.pdf")})
					yield(msg, nil)
				}
			}
		},
	}
	optMux := http.NewServeMux()
	optMux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(optCard))
	optMux.Handle("/rpc", a2asrv.NewJSONRPCHandler(a2asrv.NewHandler(optExec)))

	// 3. Streaming server where task finished right between ListTasks and SubscribeToTask (fetchTerminalFallback),
	// and where mid-session token revocation closes Ended().
	now := time.Now().UTC()
	racedTask := &a2a.Task{
		ID:        "task-raced",
		ContextID: "ctx-raced",
		Status:    a2a.TaskStatus{State: a2a.TaskStateFailed, Timestamp: &now},
		History: []*a2a.Message{
			{ID: "m1", Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("deploy")}},
			{ID: "m2", Role: a2a.MessageRoleAgent, Parts: a2a.ContentParts{a2a.NewTextPart("build failed in history")}},
		},
	}
	raceCard := &a2a.AgentCard{
		Name:         "Race Swarm",
		Version:      "1.0.0",
		Capabilities: a2a.AgentCapabilities{Streaming: true},
		SupportedInterfaces: []*a2a.AgentInterface{
			a2a.NewAgentInterface("https://race.test/rpc", a2a.TransportProtocolJSONRPC),
		},
	}
	raceHandler := a2asrv.NewHandler(&funcExecutor{}, a2asrv.WithCallInterceptors(&terminalRaceInterceptor{task: racedTask}))
	raceMux := http.NewServeMux()
	raceMux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(raceCard))
	raceMux.HandleFunc("/rpc", func(w http.ResponseWriter, r *http.Request) {
		if revokeAuth.Load() {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		a2asrv.NewJSONRPCHandler(raceHandler).ServeHTTP(w, r)
	})

	client, err := connectorsa2a.New(handlerTransport{
		t: t,
		handlers: map[string]http.Handler{
			"https://secreq.test": secMux,
			"https://opt.test":    optMux,
			"https://race.test":   raceMux,
		},
	}, nil, connectorsa2a.Limits{Timeout: 0, Result: 0, Body: 0}, discardLog())
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	// No fallback configured -> SSE returns errNotAgentCard failure.
	if _, fbFailed, fbErr := client.Open(t.Context(), connectors.Server{URL: "https://opt.test/sse", Transport: connectors.SSE}); !fbFailed.Occurred() || fbErr != nil {
		t.Errorf("Open(SSE without fallback) = %+v, %v", fbFailed, fbErr)
	}

	// SecurityRequirements without token -> Refused.
	if _, failed, err := client.Open(t.Context(), connectors.Server{URL: "https://secreq.test", Transport: connectors.StreamableHTTP}); !failed.Refused || err != nil {
		t.Fatalf("Open(secreq without token) = %+v, %v; want Refused", failed, err)
	}
	// SecurityRequirements with header -> succeeds via GetTask probe; revoking header mid-session closes Ended().
	secSess, failed, err := client.Open(t.Context(), connectors.Server{
		URL: "https://secreq.test", Transport: connectors.A2A, Headers: map[string]string{"Authorization": validHeader},
	})
	if failed.Occurred() || err != nil {
		t.Fatalf("Open(secreq with header): %+v %v", failed, err)
	}
	_ = secSess.Changed()
	revokeAuth.Store(true)
	if _, getFailed, getErr := secSess.Call(t.Context(), "get_task", json.RawMessage(`{"task_id":"t1"}`)); !getFailed.Refused || getErr != nil {
		t.Errorf("get_task after revoke = %+v, %v; want Refused", getFailed, getErr)
	}
	<-secSess.Ended()
	if _, endedTools, toolsErr := secSess.Tools(t.Context()); !endedTools.Occurred() || toolsErr != nil {
		t.Errorf("Tools() after Ended() = %+v, %v", endedTools, toolsErr)
	}
	if _, endedCall, callErr := secSess.Call(t.Context(), "get_task", json.RawMessage(`{"task_id":"t1"}`)); !endedCall.Occurred() || callErr != nil {
		t.Errorf("Call() after Ended() = %+v, %v", endedCall, callErr)
	}
	secSess.Close()
	revokeAuth.Store(false)

	// Optional SecurityRequirement [{}] connects without token; exercises direct Message, auth-required, rejected.
	optSess, failed, err := client.Open(t.Context(), connectors.Server{URL: "https://opt.test", Transport: connectors.StreamableHTTP})
	if failed.Occurred() || err != nil {
		t.Fatalf("Open(opt.test): %+v %v", failed, err)
	}
	for _, tc := range []struct {
		prompt string
		want   string
	}{
		{"msg", "[url] https://opt.test/doc.pdf"},
		{"auth", `"state":"auth-required"`},
		{"reject", `"state":"rejected"`},
	} {
		res, callFailed, callErr := optSess.Call(t.Context(), "send_task", json.RawMessage(`{"prompt":"`+tc.prompt+`"}`))
		if callFailed.Occurred() || callErr != nil || !strings.Contains(res.Content, tc.want) {
			t.Errorf("opt send_task(%s) = %+v, %+v, %v; want %s", tc.prompt, res, callFailed, callErr, tc.want)
		}
	}
	optSess.Close()

	// Race server: Subscribe triggers fetchTerminalFallback via GetTask; unknown Subscribe/Unsubscribe URIs fail;
	// streaming send_task error when auth is revoked mid-session reports Refused and closes Ended().
	raceSess, failed, err := client.Open(t.Context(), connectors.Server{URL: "https://race.test", Transport: connectors.A2A})
	if failed.Occurred() || err != nil {
		t.Fatalf("Open(race.test): %+v %v", failed, err)
	}
	raceRes, ok := raceSess.(connectors.Resources)
	if !ok {
		t.Fatal("missing connectors.Resources")
	}
	if subBad, subBadErr := raceRes.Subscribe(t.Context(), "a2a://bad"); !subBad.Occurred() || subBadErr != nil {
		t.Errorf("Subscribe(a2a://bad) = %+v, %v", subBad, subBadErr)
	}
	if unsubBad, unsubBadErr := raceRes.Unsubscribe(t.Context(), "a2a://bad"); !unsubBad.Occurred() || unsubBadErr != nil {
		t.Errorf("Unsubscribe(a2a://bad) = %+v, %v", unsubBad, unsubBadErr)
	}
	if subFailed, subErr := raceRes.Subscribe(t.Context(), connectorsa2a.UpdatesURI); subFailed.Occurred() || subErr != nil {
		t.Fatalf("Subscribe(race.test): %+v %v", subFailed, subErr)
	}
	if uri := <-raceRes.Updated(); uri != connectorsa2a.UpdatesURI {
		t.Fatalf("race Updated() = %q", uri)
	}
	fallbackRead, fbReadFailed, fbReadErr := raceRes.ReadResource(t.Context(), connectorsa2a.UpdatesURI)
	if fbReadFailed.Occurred() || fbReadErr != nil || !strings.Contains(fallbackRead.Text, `"state":"failed"`) || !strings.Contains(fallbackRead.Text, "build failed in history") {
		t.Errorf("fetchTerminalFallback = %q, %+v, %v; want failed + history text", fallbackRead.Text, fbReadFailed, fbReadErr)
	}
	revokeAuth.Store(true)
	if _, streamFailed, streamErr := raceSess.Call(t.Context(), "send_task", json.RawMessage(`{"prompt":"boom"}`)); !streamFailed.Refused || streamErr != nil {
		t.Errorf("streaming send_task after revoke = %+v, %v; want Refused", streamFailed, streamErr)
	}
	<-raceSess.Ended()
	raceSess.Close()
}

// Pipeline: Queued task updates without a server timestamp stamp UTC time across restarts
func TestPipelineQueuedTaskUpdatesWithoutAServerTimestampStampUTCTimeAcrossRestarts(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		completedTask := &a2a.Task{
			ID:        "card-55",
			ContextID: "ctx-55",
			Status: a2a.TaskStatus{
				State:   a2a.TaskStateCompleted,
				Message: a2a.NewMessage(a2a.MessageRoleAgent, a2a.NewTextPart("PR merged")),
			},
		}
		card := &a2a.AgentCard{
			Name:         "Timestamp Swarm",
			Version:      "1.0.0",
			Capabilities: a2a.AgentCapabilities{Streaming: true},
			SupportedInterfaces: []*a2a.AgentInterface{
				a2a.NewAgentInterface("https://ts.test/rpc", a2a.TransportProtocolJSONRPC),
			},
		}
		handler := a2asrv.NewHandler(&funcExecutor{}, a2asrv.WithCallInterceptors(&terminalRaceInterceptor{task: completedTask}))
		mux := http.NewServeMux()
		mux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(card))
		mux.Handle("/rpc", a2asrv.NewJSONRPCHandler(handler))

		client, err := connectorsa2a.New(handlerTransport{
			t:        t,
			handlers: map[string]http.Handler{"https://ts.test": mux},
		}, nil, defaultLimits(), discardLog())
		if err != nil {
			t.Fatalf("New: %v", err)
		}

		readOne := func() (string, string) {
			t.Helper()
			sess, failed, openErr := client.Open(t.Context(), connectors.Server{URL: "https://ts.test", Transport: connectors.A2A})
			if failed.Occurred() || openErr != nil {
				t.Fatalf("Open: %+v %v", failed, openErr)
			}
			defer sess.Close()
			resSess, ok := sess.(connectors.Resources)
			if !ok {
				t.Fatal("missing connectors.Resources")
			}
			if subFailed, subErr := resSess.Subscribe(t.Context(), connectorsa2a.UpdatesURI); subFailed.Occurred() || subErr != nil {
				t.Fatalf("Subscribe: %+v %v", subFailed, subErr)
			}
			if uri := <-resSess.Updated(); uri != connectorsa2a.UpdatesURI {
				t.Fatalf("Updated() = %q", uri)
			}
			content, readFailed, readErr := resSess.ReadResource(t.Context(), connectorsa2a.UpdatesURI)
			if readFailed.Occurred() || readErr != nil {
				t.Fatalf("ReadResource: %+v %v", readFailed, readErr)
			}
			var feed struct {
				Items []struct {
					Seq       uint64 `json:"seq"`
					Timestamp string `json:"timestamp"`
				} `json:"items"`
			}
			if unmarshalErr := json.Unmarshal([]byte(content.Text), &feed); unmarshalErr != nil || len(feed.Items) != 1 {
				t.Fatalf("unmarshal %q: err=%v items=%d", content.Text, unmarshalErr, len(feed.Items))
			}
			if feed.Items[0].Seq != 1 {
				t.Fatalf("Seq = %d, want 1", feed.Items[0].Seq)
			}
			if _, parseErr := time.Parse("2006-01-02T15:04:05.000Z", feed.Items[0].Timestamp); parseErr != nil {
				t.Fatalf("Timestamp = %q, want RFC3339 millisecond UTC (%v)", feed.Items[0].Timestamp, parseErr)
			}
			return content.Text, feed.Items[0].Timestamp
		}

		payload1, ts1 := readOne()

		waitCtx, cancel := context.WithTimeout(t.Context(), 1500*time.Millisecond)
		<-waitCtx.Done()
		cancel()

		payload2, ts2 := readOne()
		if ts1 == ts2 || payload1 == payload2 {
			t.Fatalf("expected distinct timestamps and payloads across restart: ts1=%q ts2=%q payload1=%q", ts1, ts2, payload1)
		}
	})
}
