package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/discovery"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/models"
	nestlink "github.com/duq-ecosystem/duq/internal/nest/link"
	"github.com/duq-ecosystem/duq/internal/nodes/link"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
	"github.com/duq-ecosystem/duq/internal/telemetry"
	"github.com/duq-ecosystem/duq/internal/tools"
)

type spySpanExporter struct {
	shutdowns atomic.Int32
}

func (s *spySpanExporter) ExportSpans(context.Context, []sdktrace.ReadOnlySpan) error { return nil }
func (s *spySpanExporter) Shutdown(context.Context) error {
	s.shutdowns.Add(1)
	return nil
}

type groupedToolSource struct {
	core   []tools.Tool
	groups []tools.Group
}

func (g groupedToolSource) List(context.Context) ([]tools.Tool, error) {
	return slices.Clone(g.core), nil
}
func (g groupedToolSource) Groups(context.Context) ([]tools.Group, error) {
	return slices.Clone(g.groups), nil
}

func TestParseCoreConfigAndOTLPExporter(t *testing.T) {
	t.Parallel()
	lookup := func(m map[string]string) func(string) (string, bool) {
		return func(k string) (string, bool) {
			v, ok := m[k]
			return v, ok
		}
	}

	def, err := parseCoreConfig(lookup(map[string]string{}))
	if err != nil || def.TelemetryRetentionDays != 14 || def.OTLPEndpoint != "" {
		t.Fatalf("default parseCoreConfig = (%+v, %v), want retention=14 endpoint=\"\"", def, err)
	}
	explicit, err := parseCoreConfig(lookup(map[string]string{
		"DUQ_TELEMETRY_RETENTION_DAYS": "7",
		"OTEL_EXPORTER_OTLP_ENDPOINT":  "http://otel.invalid:4318/v1/traces",
	}))
	if err != nil || explicit.TelemetryRetentionDays != 7 || explicit.OTLPEndpoint != "http://otel.invalid:4318/v1/traces" {
		t.Fatalf("explicit parseCoreConfig = (%+v, %v)", explicit, err)
	}
	for _, bad := range []string{"0", "-3", "nope"} {
		if _, err := parseCoreConfig(lookup(map[string]string{"DUQ_TELEMETRY_RETENTION_DAYS": bad})); err == nil || !strings.Contains(err.Error(), "DUQ_TELEMETRY_RETENTION_DAYS") {
			t.Fatalf("parseCoreConfig(retention=%q) err = %v, want error naming DUQ_TELEMETRY_RETENTION_DAYS", bad, err)
		}
	}

	for _, empty := range []string{"", "   "} {
		if exp, err := newOTLPSpanExporter(t.Context(), empty); err != nil || exp != nil {
			t.Fatalf("newOTLPSpanExporter(%q) = (%v, %v), want (nil, nil)", empty, exp, err)
		}
	}
	for _, badURL := range []string{"not-a-url", "ftp://collector:4318", "http://"} {
		if _, err := newOTLPSpanExporter(t.Context(), badURL); err == nil {
			t.Fatalf("newOTLPSpanExporter(%q) expected error", badURL)
		}
	}
	tp := sdktrace.NewTracerProvider()
	_, sampleSpan := tp.Tracer("test").Start(t.Context(), "probe")
	sampleSpan.End()
	roSpan, ok := sampleSpan.(sdktrace.ReadOnlySpan)
	if !ok {
		t.Fatal("sampleSpan does not implement ReadOnlySpan")
	}
	defer func() {
		if err := tp.Shutdown(t.Context()); err != nil {
			t.Errorf("tp.Shutdown = %v", err)
		}
	}()
	for _, tc := range []struct {
		endpoint string
		wantPath string
	}{
		{endpoint: "  http://127.0.0.1:4318  ", wantPath: "/v1/traces"},
		{endpoint: "http://127.0.0.1:4318/", wantPath: "/v1/traces"},
		{endpoint: "http://127.0.0.1:4318/custom/traces", wantPath: "/custom/traces"},
	} {
		var gotMethod, gotPath string
		client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			gotMethod = r.Method
			gotPath = r.URL.Path
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(bytes.NewReader(nil)),
				Request:    r,
			}, nil
		})}
		exp, err := newOTLPSpanExporterWithOptions(
			t.Context(),
			tc.endpoint,
			otlptracehttp.WithHTTPClient(client),
			otlptracehttp.WithRetry(otlptracehttp.RetryConfig{Enabled: false}),
		)
		if err != nil || exp == nil {
			t.Fatalf("newOTLPSpanExporterWithOptions(%q) = (%v, %v)", tc.endpoint, exp, err)
		}
		if err := exp.ExportSpans(t.Context(), []sdktrace.ReadOnlySpan{roSpan}); err != nil {
			t.Fatalf("ExportSpans(%q) = %v", tc.endpoint, err)
		}
		if gotMethod != http.MethodPost || gotPath != tc.wantPath {
			t.Fatalf("endpoint %q sent %s %q, want POST %q", tc.endpoint, gotMethod, gotPath, tc.wantPath)
		}
		if err := exp.Shutdown(t.Context()); err != nil {
			t.Fatalf("exp.Shutdown(%q) = %v", tc.endpoint, err)
		}
	}
}

func TestInitCoreTelemetryWiresExporterAndSkipsWhenEmpty(t *testing.T) {
	t.Parallel()
	engMap := map[models.Level]engine.Engine{
		models.Default: enginetest.New(func(context.Context, engine.Request) (engine.Reply, error) {
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "ok")}, nil
		}),
	}
	cfg := setup{config: config{JournalResult: 16384}, telemetryRetentionDays: 14}
	var calls int
	open := outside{spanExporter: func(_ context.Context, ep string) (sdktrace.SpanExporter, error) {
		calls++
		t.Fatalf("spanExporter unexpectedly called for empty endpoint: %q", ep)
		return nil, errors.New("unexpected spanExporter call")
	}}
	col, err := initCoreTelemetry(t.Context(), "native", engMap, &cfg, database{}, open)
	if err != nil {
		t.Fatalf("initCoreTelemetry(empty endpoint) = %v", err)
	}
	if err := col.Shutdown(t.Context()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if calls != 0 {
		t.Fatalf("calls = %d, want 0", calls)
	}

	spy := &spySpanExporter{}
	cfg.otlpEndpoint = "http://collector.invalid:4318/v1/traces"
	open.spanExporter = func(_ context.Context, ep string) (sdktrace.SpanExporter, error) {
		calls++
		if ep != cfg.otlpEndpoint {
			t.Fatalf("endpoint = %q, want %q", ep, cfg.otlpEndpoint)
		}
		return spy, nil
	}
	col2, err := initCoreTelemetry(t.Context(), "native", map[models.Level]engine.Engine{}, &cfg, database{}, open)
	if err != nil {
		t.Fatalf("initCoreTelemetry(with endpoint) = %v", err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
	if err := col2.Shutdown(t.Context()); err != nil {
		t.Fatalf("col2.Shutdown: %v", err)
	}
	if spy.shutdowns.Load() != 1 {
		t.Fatalf("spy.shutdowns = %d, want 1", spy.shutdowns.Load())
	}

	boom := errors.New("exporter boom")
	open.spanExporter = func(context.Context, string) (sdktrace.SpanExporter, error) {
		return nil, boom
	}
	if _, err := initCoreTelemetry(t.Context(), "native", map[models.Level]engine.Engine{}, &cfg, database{}, open); !errors.Is(err, boom) {
		t.Fatalf("initCoreTelemetry error = %v, want %v", err, boom)
	}
}

func TestWrapDiscoveryToolsChatToolsAndAgentHooks(t *testing.T) {
	t.Parallel()
	col, err := telemetry.New(telemetry.Config{ServiceName: "duqcore"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if shutErr := col.Shutdown(t.Context()); shutErr != nil {
			t.Errorf("Shutdown: %v", shutErr)
		}
	}()

	disc, err := discovery.New(discovery.Limits{Search: 5, Listing: 4096})
	if err != nil {
		t.Fatal(err)
	}
	if wrapDiscoveryTools(nil, disc.Of) == nil || wrapDiscoveryTools(col, nil) != nil {
		t.Fatal("wrapDiscoveryTools nil guards failed")
	}
	if startAgentTurn(nil) != nil || tagAgentCompaction(nil) != nil {
		t.Fatal("agent hook nil guards failed")
	}

	raw := groupedToolSource{
		core: []tools.Tool{{
			Name:        "core_echo",
			Description: "echo",
			InputSchema: json.RawMessage(`{"type":"object"}`),
			Call:        func(context.Context, json.RawMessage) (tools.Result, error) { return tools.Result{Content: "ok"}, nil },
		}},
		groups: []tools.Group{{
			Name: "srv",
			Held: []tools.Tool{{
				Name:        "srv_ping",
				Description: "ping",
				InputSchema: json.RawMessage(`{"type":"object"}`),
				Call: func(context.Context, json.RawMessage) (tools.Result, error) {
					return tools.Result{Content: "pong"}, nil
				},
			}},
		}},
	}
	prov := wrapDiscoveryTools(col, disc.Of)(col.WrapSource(raw))
	list, err := prov.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	byName := make(map[string]tools.Tool, len(list))
	for _, tl := range list {
		byName[tl.Name] = tl
	}
	if _, err := byName["core_echo"].Call(t.Context(), json.RawMessage(`{}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := byName["tool_search"].Call(t.Context(), json.RawMessage(`{"query":"ping"}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := byName["tool_describe"].Call(t.Context(), json.RawMessage(`{"name":"srv_ping"}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := byName["tool_call"].Call(t.Context(), json.RawMessage(`{"name":"srv_ping","arguments":{}}`)); err != nil {
		t.Fatal(err)
	}
	chatTools := wrapToolList(t.Context(), col, []tools.Tool{{
		Name:        "chat_action",
		InputSchema: json.RawMessage(`{"type":"object"}`),
		Call:        func(context.Context, json.RawMessage) (tools.Result, error) { return tools.Result{Content: "ok"}, nil },
	}})
	if _, err := chatTools[0].Call(t.Context(), json.RawMessage(`{}`)); err != nil {
		t.Fatal(err)
	}

	turnCtx, finish := startAgentTurn(col)(t.Context(), 7, "message", "telegram")
	compactCtx := tagAgentCompaction(col)(turnCtx, 7)
	cheapEng := col.WrapEngine("native", "flash", "cheap", enginetest.New(func(context.Context, engine.Request) (engine.Reply, error) {
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "summary")}, nil
	}))
	if _, err := cheapEng.Step(compactCtx, engine.Request{}); err != nil {
		t.Fatal(err)
	}
	finish("ok", nil)

	snap, err := col.Snapshot(t.Context(), telemetry.Query{Window: "1h", SpanLimit: 50})
	if err != nil {
		t.Fatal(err)
	}
	coreSpans := 0
	var sawSearch, sawDescribe, sawWrapper, sawInner, sawChat, sawTurn, sawCompact bool
	for _, sp := range snap.Spans {
		switch sp.Name {
		case "duq.turn":
			sawTurn = sp.Turn == 7 && sp.Attributes["duq.turn.kind"] == "message" && sp.Attributes["duq.channel"] == "telegram"
		case "duq.engine.step":
			sawCompact = sp.Turn == 7 && sp.Attributes["duq.task"] == "compaction"
		case "duq.tool.call":
			switch sp.Attributes["gen_ai.tool.name"] {
			case "core_echo":
				coreSpans++
			case "tool_search":
				sawSearch = sp.Attributes["duq.discovery_wrapper"] == "true"
			case "tool_describe":
				sawDescribe = sp.Attributes["duq.discovery_wrapper"] == "true"
			case "tool_call":
				sawWrapper = sp.Attributes["duq.discovery_wrapper"] == "true"
			case "srv_ping":
				sawInner = sp.Attributes["duq.discovery_wrapper"] == ""
			case "chat_action":
				sawChat = true
			}
		}
	}
	if coreSpans != 1 || !sawSearch || !sawDescribe || !sawWrapper || !sawInner || !sawChat || !sawTurn || !sawCompact {
		t.Fatalf("spans mismatch: coreSpans=%d search=%v describe=%v wrapper=%v inner=%v chat=%v turn=%v compact=%v spans=%+v",
			coreSpans, sawSearch, sawDescribe, sawWrapper, sawInner, sawChat, sawTurn, sawCompact, snap.Spans)
	}
}

func TestToClientTelemetryMapsExtendedFields(t *testing.T) {
	t.Parallel()
	in := telemetry.Snapshot{
		Window:       "24h",
		DroppedSpans: 3,
		DroppedUsage: 5,
		Tokens: telemetry.TokenStats{
			InputTokens:           100,
			OutputTokens:          20,
			CacheReadTokens:       30,
			CacheCreationTokens:   40,
			ReasoningTokens:       50,
			UsageUnavailableCount: 2,
		},
		Tasks: []telemetry.TaskStats{{
			Task:                  "compaction",
			Calls:                 4,
			Errors:                1,
			InputTokens:           10,
			OutputTokens:          5,
			CacheReadTokens:       6,
			CacheCreationTokens:   7,
			ReasoningTokens:       8,
			UsageUnavailableCount: 1,
			AvgDurationMs:         120,
			P95DurationMs:         250,
			MaxDurationMs:         300,
		}},
		Engines: []telemetry.EngineStats{{
			Engine:                "native",
			Level:                 "cheap",
			Calls:                 4,
			CacheCreationTokens:   7,
			ReasoningTokens:       8,
			UsageUnavailableCount: 1,
		}},
		Tools: []telemetry.ToolStats{{
			Name:          "bash",
			Calls:         9,
			Errors:        2,
			AvgDurationMs: 50,
			P95DurationMs: 180,
			MaxDurationMs: 220,
		}},
	}
	got := toClientTelemetry(in)
	if got.DroppedSpans != 3 || got.DroppedUsage != 5 ||
		got.Tokens.CacheCreationTokens != 40 || got.Tokens.ReasoningTokens != 50 || got.Tokens.UsageUnavailableCount != 2 {
		t.Fatalf("tokens/drops mismatch: %+v", got)
	}
	if len(got.Tasks) != 1 ||
		got.Tasks[0].Task != "compaction" ||
		got.Tasks[0].Calls != 4 ||
		got.Tasks[0].Errors != 1 ||
		got.Tasks[0].InputTokens != 10 ||
		got.Tasks[0].OutputTokens != 5 ||
		got.Tasks[0].CacheReadTokens != 6 ||
		got.Tasks[0].CacheCreationTokens != 7 ||
		got.Tasks[0].ReasoningTokens != 8 ||
		got.Tasks[0].UsageUnavailableCount != 1 ||
		got.Tasks[0].AvgDurationMs != 120 ||
		got.Tasks[0].P95DurationMs != 250 ||
		got.Tasks[0].MaxDurationMs != 300 {
		t.Fatalf("tasks mismatch: %+v", got.Tasks)
	}
	if len(got.Engines) != 1 || got.Engines[0].CacheCreationTokens != 7 || got.Engines[0].ReasoningTokens != 8 || got.Engines[0].UsageUnavailableCount != 1 {
		t.Fatalf("engines mismatch: %+v", got.Engines)
	}
	if len(got.Tools) != 1 || got.Tools[0].P95DurationMs != 180 {
		t.Fatalf("tools mismatch: %+v", got.Tools)
	}
}

func TestSetTracePropagatorAndGRPCServers(t *testing.T) {
	t.Parallel()
	setTracePropagator()
	if got := otel.GetTextMapPropagator().Fields(); !slices.Contains(got, "traceparent") {
		t.Fatalf("propagator fields = %v, want traceparent", got)
	}
	nestSrv := newNestGRPCServer(nestlink.New(secretstest.New(), slog.New(slog.DiscardHandler)))
	if nestSrv == nil {
		t.Fatal("newNestGRPCServer returned nil")
	}
	nestSrv.Stop()
	linkSrv := newLinkGRPCServer(grpc.Creds(insecure.NewCredentials()), link.New(secretstest.New(), slog.New(slog.DiscardHandler)))
	if linkSrv == nil {
		t.Fatal("newLinkGRPCServer returned nil")
	}
	linkSrv.Stop()
}
