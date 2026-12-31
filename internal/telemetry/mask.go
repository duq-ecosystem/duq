package telemetry

import (
	"context"
	"errors"
	"fmt"
	"math/bits"
	"strings"
	"unicode/utf8"

	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

const (
	redactedSecret        = "[redacted]"
	maxAttrValueBytes     = 1024
	base64RedactThreshold = 256
)

// MaskingSpanProcessor redacts secrets, strips raw base64 media payloads, and bounds string attribute lengths before
// forwarding completed spans to downstream processors.
type MaskingSpanProcessor struct {
	next []sdktrace.SpanProcessor
}

// NewMaskingSpanProcessor returns a SpanProcessor that sanitizes every completed span before handing it to next.
func NewMaskingSpanProcessor(next ...sdktrace.SpanProcessor) *MaskingSpanProcessor {
	processors := make([]sdktrace.SpanProcessor, 0, len(next))
	for _, p := range next {
		if p != nil {
			processors = append(processors, p)
		}
	}
	return &MaskingSpanProcessor{next: processors}
}

// OnStart forwards span start notifications to downstream processors.
func (m *MaskingSpanProcessor) OnStart(parent context.Context, s sdktrace.ReadWriteSpan) {
	if m == nil {
		return
	}
	for _, p := range m.next {
		p.OnStart(parent, s)
	}
}

// OnEnd masks attributes, status descriptions, and events before passing the span downstream.
func (m *MaskingSpanProcessor) OnEnd(s sdktrace.ReadOnlySpan) {
	if m == nil || s == nil {
		return
	}
	masked := &maskedSpan{
		ReadOnlySpan: s,
		attrs:        maskAttributes(s.Attributes()),
		status:       maskStatus(s.Status()),
		events:       maskEvents(s.Events()),
	}
	for _, p := range m.next {
		p.OnEnd(masked)
	}
}

// Shutdown shuts down every downstream processor and joins any errors.
func (m *MaskingSpanProcessor) Shutdown(ctx context.Context) error {
	if m == nil {
		return nil
	}
	var errs []error
	for _, p := range m.next {
		errs = append(errs, p.Shutdown(ctx))
	}
	return errors.Join(errs...)
}

// ForceFlush flushes every downstream processor and joins any errors.
func (m *MaskingSpanProcessor) ForceFlush(ctx context.Context) error {
	if m == nil {
		return nil
	}
	var errs []error
	for _, p := range m.next {
		errs = append(errs, p.ForceFlush(ctx))
	}
	return errors.Join(errs...)
}

type maskedSpan struct {
	sdktrace.ReadOnlySpan
	attrs  []attribute.KeyValue
	status sdktrace.Status
	events []sdktrace.Event
}

func (s *maskedSpan) Attributes() []attribute.KeyValue { return s.attrs }
func (s *maskedSpan) Status() sdktrace.Status          { return s.status }
func (s *maskedSpan) Events() []sdktrace.Event         { return s.events }

func maskStatus(st sdktrace.Status) sdktrace.Status {
	if st.Description == "" {
		return st
	}
	st.Description = truncateUTF8(scrubString(st.Description), maxAttrValueBytes)
	return st
}

func maskEvents(in []sdktrace.Event) []sdktrace.Event {
	if len(in) == 0 {
		return nil
	}
	out := make([]sdktrace.Event, len(in))
	for i, ev := range in {
		ev.Name = truncateUTF8(scrubString(ev.Name), maxAttrValueBytes)
		ev.Attributes = maskAttributes(ev.Attributes)
		out[i] = ev
	}
	return out
}

func maskAttributes(in []attribute.KeyValue) []attribute.KeyValue {
	if len(in) == 0 {
		return nil
	}
	out := make([]attribute.KeyValue, len(in))
	for i, kv := range in {
		key := string(kv.Key)
		switch {
		case isSensitiveKey(key):
			out[i] = attribute.String(key, redactedSecret)
		case isMediaKey(key):
			out[i] = maskMediaAttribute(key, kv.Value)
		default:
			out[i] = maskAttributeValue(kv)
		}
	}
	return out
}

func maskMediaAttribute(key string, v attribute.Value) attribute.KeyValue {
	if v.Type() == attribute.STRING {
		s := v.AsString()
		if s == "" {
			return attribute.String(key, "")
		}
		return attribute.String(key, formatRedactedBase64(estimateMediaBytes(s)))
	}
	return attribute.String(key, redactedSecret)
}

func maskAttributeValue(kv attribute.KeyValue) attribute.KeyValue {
	return attribute.KeyValue{Key: kv.Key, Value: maskValue(kv.Value)}
}

func maskValue(v attribute.Value) attribute.Value {
	switch v.Type() {
	case attribute.STRING:
		return attribute.StringValue(truncateUTF8(scrubString(v.AsString()), maxAttrValueBytes))
	case attribute.STRINGSLICE:
		src := v.AsStringSlice()
		dst := make([]string, len(src))
		for i, s := range src {
			dst[i] = truncateUTF8(scrubString(s), maxAttrValueBytes)
		}
		return attribute.StringSliceValue(dst)
	case attribute.BYTESLICE:
		if n := len(v.AsByteSlice()); n > 0 {
			return attribute.StringValue(formatRedactedBase64(n))
		}
		return v
	case attribute.SLICE:
		return maskSliceValue(v.AsSlice())
	case attribute.MAP:
		return attribute.MapValue(maskAttributes(v.AsMap())...)
	case attribute.EMPTY, attribute.BOOL, attribute.INT64, attribute.FLOAT64, attribute.BOOLSLICE, attribute.INT64SLICE, attribute.FLOAT64SLICE:
		return v
	default:
		return v
	}
}

func maskSliceValue(src []attribute.Value) attribute.Value {
	dst := make([]attribute.Value, len(src))
	for i, elem := range src {
		dst[i] = maskValue(elem)
	}
	return attribute.SliceValue(dst...)
}

func isSensitiveKey(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	if lower == "" {
		return false
	}
	if strings.HasPrefix(lower, "duq_") && strings.HasSuffix(lower, "_key") {
		return true
	}
	if containsAnyNeedle(lower) {
		return true
	}
	return lower == "token" || strings.HasSuffix(lower, "_token") || strings.HasSuffix(lower, ".token") || strings.HasSuffix(lower, "-token")
}

func containsAnyNeedle(lower string) bool {
	for _, needle := range []string{
		"authorization", "set-cookie", "cookie", "api_key", "apikey", "api-key",
		"private_key", "private-key", "secret", "password", "passwd", "credential",
	} {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return false
}

func isMediaKey(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	switch lower {
	case "image_url", "image_base64", "audio_base64", "blob", "screenshot":
		return true
	}
	for _, suffix := range []string{".image_url", ".image_base64", ".audio_base64", ".blob", ".screenshot", "_image_base64", "_audio_base64"} {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}
	return false
}

func scrubString(s string) string {
	if s == "" {
		return s
	}
	s = scrubDataURIs(s)
	s = scrubAuthSchemes(s)
	s = scrubSKTokens(s)
	s = scrubLongBase64(s)
	return s
}

func indexASCIIFold(s, lowerNeedle string) int {
	n := len(lowerNeedle)
	if n == 0 {
		return 0
	}
	for i := 0; i+n <= len(s); i++ {
		if matchASCIIFoldAt(s, i, lowerNeedle) {
			return i
		}
	}
	return -1
}

func matchASCIIFoldAt(s string, start int, lowerNeedle string) bool {
	for j := range len(lowerNeedle) {
		c := s[start+j]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != lowerNeedle[j] {
			return false
		}
	}
	return true
}

func scrubDataURIs(s string) string {
	var b strings.Builder
	rest := s
	for {
		idx := indexASCIIFold(rest, "data:")
		if idx < 0 {
			if b.Len() == 0 {
				return s
			}
			b.WriteString(rest)
			return b.String()
		}
		b.WriteString(rest[:idx])
		afterData := rest[idx:]
		markerIdx := indexASCIIFold(afterData, ";base64,")
		if markerIdx < 0 || markerIdx > 64 {
			b.WriteString(afterData[:5])
			rest = afterData[5:]
			continue
		}
		payloadStart := markerIdx + len(";base64,")
		end := payloadStart
		for end < len(afterData) && isBase64Byte(afterData[end]) {
			end++
		}
		payload := afterData[payloadStart:end]
		b.WriteString(formatRedactedBase64(base64DecodedLen(payload)))
		rest = afterData[end:]
	}
}

func scrubAuthSchemes(s string) string {
	for _, scheme := range []string{"bearer ", "basic "} {
		s = scrubSchemePrefix(s, scheme)
	}
	return s
}

func scrubSchemePrefix(s, lowerScheme string) string {
	var b strings.Builder
	rest := s
	for {
		idx := indexASCIIFold(rest, lowerScheme)
		if idx < 0 {
			if b.Len() == 0 {
				return s
			}
			b.WriteString(rest)
			return b.String()
		}
		if idx > 0 && isTokenWordByte(rest[idx-1]) {
			b.WriteString(rest[:idx+len(lowerScheme)])
			rest = rest[idx+len(lowerScheme):]
			continue
		}
		b.WriteString(rest[:idx+len(lowerScheme)])
		after := rest[idx+len(lowerScheme):]
		end := 0
		for end < len(after) && isSecretValueByte(after[end]) {
			end++
		}
		if end == 0 {
			rest = after
			continue
		}
		b.WriteString(redactedSecret)
		rest = after[end:]
	}
}

func scrubSKTokens(s string) string {
	var b strings.Builder
	rest := s
	for {
		idx := strings.Index(rest, "sk-")
		if idx < 0 {
			if b.Len() == 0 {
				return s
			}
			b.WriteString(rest)
			return b.String()
		}
		if idx > 0 && isTokenWordByte(rest[idx-1]) {
			b.WriteString(rest[:idx+3])
			rest = rest[idx+3:]
			continue
		}
		end := idx + 3
		for end < len(rest) && isSKTokenByte(rest[end]) {
			end++
		}
		if end-(idx+3) < 8 {
			b.WriteString(rest[:end])
			rest = rest[end:]
			continue
		}
		b.WriteString(rest[:idx])
		b.WriteString(redactedSecret)
		rest = rest[end:]
	}
}

func scrubLongBase64(s string) string {
	if len(s) < base64RedactThreshold {
		return s
	}
	var b strings.Builder
	i := 0
	for i < len(s) {
		if !isBase64Byte(s[i]) {
			b.WriteByte(s[i])
			i++
			continue
		}
		end := i
		for end < len(s) && isBase64Byte(s[end]) {
			end++
		}
		run := s[i:end]
		if len(run) >= base64RedactThreshold && looksLikeBase64(run) {
			b.WriteString(formatRedactedBase64(base64DecodedLen(run)))
		} else {
			b.WriteString(run)
		}
		i = end
	}
	return b.String()
}

func looksLikeBase64(s string) bool {
	var mask uint8
	for i := range len(s) {
		mask |= base64CharClass(s[i])
		if bits.OnesCount8(mask) >= 3 {
			return true
		}
	}
	return false
}

func base64CharClass(c byte) uint8 {
	switch {
	case c >= 'A' && c <= 'Z':
		return 1
	case c >= 'a' && c <= 'z':
		return 2
	case c >= '0' && c <= '9':
		return 4
	case c == '+' || c == '/' || c == '=':
		return 8
	default:
		return 0
	}
}

func isBase64Byte(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
		c == '+' || c == '/' || c == '=' || c == '_' || c == '-'
}

func isSKTokenByte(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '-'
}

func isTokenWordByte(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '-'
}

func isSecretValueByte(c byte) bool {
	return c > ' ' && c != '"' && c != '\'' && c != ',' && c != ';' && c != ')' && c != ']' && c != '}'
}

func estimateMediaBytes(s string) int {
	if idx := indexASCIIFold(s, ";base64,"); idx >= 0 {
		payload := s[idx+len(";base64,"):]
		end := 0
		for end < len(payload) && isBase64Byte(payload[end]) {
			end++
		}
		return base64DecodedLen(payload[:end])
	}
	if len(s) >= 4 && looksLikeBase64(s) {
		return base64DecodedLen(s)
	}
	return len(s)
}

func base64DecodedLen(payload string) int {
	n := len(payload)
	if n == 0 {
		return 0
	}
	pad := 0
	if n >= 1 && payload[n-1] == '=' {
		pad++
	}
	if n >= 2 && payload[n-2] == '=' {
		pad++
	}
	decoded := (n*3)/4 - pad
	if decoded < 0 {
		return 0
	}
	return decoded
}

func formatRedactedBase64(n int) string {
	return fmt.Sprintf("[redacted base64 %d bytes]", n)
}

func truncateUTF8(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	ellipsis := "…"
	if maxBytes <= len(ellipsis) {
		bound := maxBytes
		for bound > 0 && !utf8.RuneStart(s[bound]) {
			bound--
		}
		return s[:bound]
	}
	bound := maxBytes - len(ellipsis)
	for bound > 0 && !utf8.RuneStart(s[bound]) {
		bound--
	}
	return s[:bound] + ellipsis
}
