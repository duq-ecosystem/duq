package telemetry_test

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/duq-ecosystem/duq/internal/telemetry"
)

// Pipeline: MaskingSpanProcessor redacts secrets and strips raw base64 payloads before dual export
func TestMaskingSpanProcessorRedactsSecretsMediaAndBoundsAttributes(t *testing.T) {
	t.Parallel()
	exp := tracetest.NewInMemoryExporter()
	masker := telemetry.NewMaskingSpanProcessor(nil, sdktrace.NewSimpleSpanProcessor(exp))
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(masker))
	defer func() {
		if err := tp.Shutdown(t.Context()); err != nil {
			t.Errorf("Shutdown: %v", err)
		}
	}()

	rawImg := []byte(strings.Repeat("image-bytes-0123456789", 20))
	b64Img := base64.StdEncoding.EncodeToString(rawImg)
	dataURI := "prefix data:image/jpeg;base64," + b64Img + " suffix"
	longText := strings.Repeat("Привет", 250) // > 1024 UTF-8 bytes
	wantDataURI := fmt.Sprintf("prefix [redacted base64 %d bytes] suffix", len(rawImg))
	wantRawB64 := fmt.Sprintf("[redacted base64 %d bytes]", len(rawImg))
	multibyte := "İİİİ Bearer mb-secret Basic mb-basic data:image/png;base64," + b64Img

	_, sp := tp.Tracer("duq").Start(t.Context(), "duq.tool.call", trace.WithAttributes(
		attribute.String("authorization", "Bearer super-secret-jwt"),
		attribute.String("http.cookie", "sid=abc123"),
		attribute.String("set-cookie", "sid=xyz"),
		attribute.String("api_key", "my-key"),
		attribute.String("x-api-key", "another-key"),
		attribute.String("gen_ai.usage.api_key", "leak-under-usage-prefix"),
		attribute.String("client_secret", "shh"),
		attribute.String("db.password", "pw"),
		attribute.String("oauth.credential", "cred"),
		attribute.String("ssh.private_key", "pem"),
		attribute.String("bot_token", "123:abc"),
		attribute.String("DUQ_STORE_KEY", "hexkey"),
		attribute.String("DUQ_NODE_KEY", "nodekey"),
		// Non-secret token accounting and watchdog keys MUST survive unredacted.
		attribute.Int64("gen_ai.usage.input_tokens", 1234),
		attribute.Int64("gen_ai.usage.output_tokens", 567),
		attribute.Int64("duq.usage.cache_read_input_tokens", 400),
		attribute.Int64("duq.usage.cache_creation_input_tokens", 100),
		attribute.Int64("duq.usage.reasoning_output_tokens", 50),
		attribute.Int64("duq.token_alert.multiplier", 2),
		attribute.String("token.type", "input"),
		// Media keys and free-form base64 / secrets.
		attribute.String("image_url", "data:image/png;base64,"+b64Img),
		attribute.String("duq.screenshot", b64Img),
		attribute.String("audio_base64", ""),
		attribute.String("blob", "rawblob"),
		attribute.ByteSlice("raw_bytes", []byte{1, 2, 3, 4, 5}),
		attribute.ByteSlice("empty_bytes", nil),
		attribute.Slice("nested_slice",
			attribute.StringValue("İİ Bearer slice-nested"),
			attribute.ByteSliceValue([]byte{9, 8, 7}),
			attribute.Int64Value(7),
		),
		attribute.Map("nested_map",
			attribute.String("api_key", "nested-secret"),
			attribute.String("msg", "İİ Bearer map-secret"),
		),
		attribute.String("note", dataURI),
		attribute.String("multibyte", multibyte),
		attribute.String("args", "call with Bearer abc.def.ghi and Basic dXNlcjpwYXNz and sk-ant-1234567890abcdef and short sk-1234"),
		attribute.String("raw_b64", b64Img),
		attribute.String("long_utf8", longText),
		attribute.String("short_id", "task-alpha"),
		attribute.StringSlice("headers", []string{"Bearer slice-tok", "ok"}),
		attribute.Bool("flag", true),
	))
	sp.AddEvent("exception", trace.WithAttributes(
		attribute.String("exception.message", "failed with sk-proj-abcdef1234567890 and "+dataURI),
	))
	sp.SetStatus(codes.Error, "401 İİ Bearer leak-in-status sk-live-9876543210fedcba")
	sp.End()

	if err := tp.ForceFlush(t.Context()); err != nil {
		t.Fatalf("ForceFlush: %v", err)
	}
	spans := exp.GetSpans()
	if len(spans) != 1 {
		t.Fatalf("len(spans) = %d, want 1", len(spans))
	}
	attrs := make(map[string]attribute.Value, len(spans[0].Attributes))
	for _, a := range spans[0].Attributes {
		attrs[string(a.Key)] = a.Value
	}

	for _, k := range []string{
		"authorization", "http.cookie", "set-cookie", "api_key", "x-api-key",
		"gen_ai.usage.api_key", "client_secret", "db.password", "oauth.credential",
		"ssh.private_key", "bot_token", "DUQ_STORE_KEY", "DUQ_NODE_KEY",
	} {
		if got := attrs[k].AsString(); got != "[redacted]" {
			t.Errorf("attr[%s] = %q, want [redacted]", k, got)
		}
	}
	if attrs["gen_ai.usage.input_tokens"].AsInt64() != 1234 ||
		attrs["gen_ai.usage.output_tokens"].AsInt64() != 567 ||
		attrs["duq.usage.cache_read_input_tokens"].AsInt64() != 400 ||
		attrs["duq.usage.cache_creation_input_tokens"].AsInt64() != 100 ||
		attrs["duq.usage.reasoning_output_tokens"].AsInt64() != 50 ||
		attrs["duq.token_alert.multiplier"].AsInt64() != 2 ||
		attrs["token.type"].AsString() != "input" {
		t.Errorf("non-secret token attributes were corrupted: %+v", attrs)
	}
	if got := attrs["image_url"].AsString(); got != wantRawB64 {
		t.Errorf("image_url = %q, want %q", got, wantRawB64)
	}
	if got := attrs["duq.screenshot"].AsString(); got != wantRawB64 {
		t.Errorf("duq.screenshot = %q, want %q", got, wantRawB64)
	}
	if got := attrs["audio_base64"].AsString(); got != "" {
		t.Errorf("audio_base64 = %q, want empty", got)
	}
	if got := attrs["blob"].AsString(); got != "[redacted base64 7 bytes]" {
		t.Errorf("blob = %q", got)
	}
	if got := attrs["raw_bytes"].AsString(); got != "[redacted base64 5 bytes]" {
		t.Errorf("raw_bytes = %q", got)
	}
	if got := attrs["empty_bytes"].AsByteSlice(); len(got) != 0 {
		t.Errorf("empty_bytes = %v", got)
	}
	nestedSlice := attrs["nested_slice"].AsSlice()
	if len(nestedSlice) != 3 ||
		nestedSlice[0].AsString() != "İİ Bearer [redacted]" ||
		nestedSlice[1].AsString() != "[redacted base64 3 bytes]" ||
		nestedSlice[2].AsInt64() != 7 {
		t.Errorf("nested_slice = %+v", nestedSlice)
	}
	nestedMap := make(map[string]string)
	for _, kv := range attrs["nested_map"].AsMap() {
		nestedMap[string(kv.Key)] = kv.Value.AsString()
	}
	if nestedMap["api_key"] != "[redacted]" || nestedMap["msg"] != "İİ Bearer [redacted]" {
		t.Errorf("nested_map = %+v", nestedMap)
	}
	if got := attrs["note"].AsString(); got != wantDataURI {
		t.Errorf("note = %q, want %q", got, wantDataURI)
	}
	if got, want := attrs["multibyte"].AsString(), "İİİİ Bearer [redacted] Basic [redacted] "+wantRawB64; got != want {
		t.Errorf("multibyte = %q, want %q", got, want)
	}
	if got, want := attrs["args"].AsString(), "call with Bearer [redacted] and Basic [redacted] and [redacted] and short sk-1234"; got != want {
		t.Errorf("args = %q, want %q", got, want)
	}
	if got := attrs["raw_b64"].AsString(); got != wantRawB64 {
		t.Errorf("raw_b64 = %q, want %q", got, wantRawB64)
	}
	if got := attrs["long_utf8"].AsString(); !utf8.ValidString(got) || len(got) > 1024 || !strings.HasSuffix(got, "…") {
		t.Errorf("long_utf8 invalid: valid=%v len=%d", utf8.ValidString(got), len(got))
	}
	if got := attrs["short_id"].AsString(); got != "task-alpha" {
		t.Errorf("short_id = %q, want task-alpha", got)
	}
	if got := attrs["headers"].AsStringSlice(); len(got) != 2 || got[0] != "Bearer [redacted]" || got[1] != "ok" {
		t.Errorf("headers = %v", got)
	}
	if !attrs["flag"].AsBool() {
		t.Error("flag should remain true")
	}

	if got, want := spans[0].Status.Description, "401 İİ Bearer [redacted] [redacted]"; got != want {
		t.Errorf("status description = %q, want %q", got, want)
	}
	if len(spans[0].Events) != 1 {
		t.Fatalf("len(events) = %d", len(spans[0].Events))
	}
	evMsg := spans[0].Events[0].Attributes[0].Value.AsString()
	if got, want := evMsg, "failed with [redacted] and "+wantDataURI; got != want {
		t.Errorf("event attr = %q, want %q", got, want)
	}

	var nilMask *telemetry.MaskingSpanProcessor
	nilMask.OnStart(t.Context(), nil)
	nilMask.OnEnd(nil)
	if err := nilMask.ForceFlush(t.Context()); err != nil || nilMask.Shutdown(t.Context()) != nil {
		t.Fatalf("nil masker methods returned error: %v", err)
	}
}

func TestMaskingSpanProcessorRunsAheadOfExternalExporterAndRing(t *testing.T) {
	t.Parallel()
	ext := tracetest.NewInMemoryExporter()
	col, err := telemetry.New(telemetry.Config{
		ExternalSpanExporter: ext,
	})
	if err != nil {
		t.Fatalf("telemetry.New: %v", err)
	}
	_ = col.RecordNodeError(t.Context(), "phone", "Bearer secret-node-token failed")
	if err := col.ForceFlush(t.Context()); err != nil {
		t.Fatalf("ForceFlush: %v", err)
	}
	extSpans := ext.GetSpans()
	if len(extSpans) != 1 || extSpans[0].Status.Description != "Bearer [redacted] failed" {
		t.Fatalf("external exporter span not masked: %+v", extSpans)
	}
	if err := col.Shutdown(t.Context()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	snap, err := col.Snapshot(t.Context(), telemetry.Query{Window: "1h", ErrorsOnly: true})
	if err != nil || len(snap.Spans) != 1 {
		t.Fatalf("snap = %+v (err=%v)", snap, err)
	}
	if snap.Spans[0].Error != "Bearer [redacted] failed" {
		t.Fatalf("ring span error not masked: %+v", snap.Spans[0])
	}
}
