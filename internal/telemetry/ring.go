package telemetry

import (
	"context"
	"maps"
	"slices"
	"sync"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// SpanItem holds one completed OpenTelemetry span in the ring buffer, persistent store, or snapshot.
type SpanItem struct {
	TraceID      string            `json:"trace_id"`
	SpanID       string            `json:"span_id"`
	ParentSpanID string            `json:"parent_span_id,omitempty"`
	Name         string            `json:"name"`
	Kind         string            `json:"kind,omitempty"`
	Turn         int64             `json:"turn,omitempty"`
	StartedAt    string            `json:"started_at"`
	DurationMs   int64             `json:"duration_ms"`
	Status       string            `json:"status"`
	Error        string            `json:"error,omitempty"`
	Attributes   map[string]string `json:"attributes,omitempty"`
	Events       []SpanEventRecord `json:"events,omitempty"`
}

// spanRing is a bounded thread-safe ring buffer implementing sdktrace.SpanProcessor.
// Pipeline: Span ring buffer retains the newest bounded spans in reverse chronological order
type spanRing struct {
	mu    sync.Mutex
	items []SpanItem
	cap   int
	head  int
	count int
}

func newSpanRing(capacity int) *spanRing {
	return &spanRing{
		items: make([]SpanItem, capacity),
		cap:   capacity,
	}
}

func (r *spanRing) OnStart(context.Context, sdktrace.ReadWriteSpan) {}

func (r *spanRing) OnEnd(s sdktrace.ReadOnlySpan) {
	item := convertSpan(s)
	r.mu.Lock()
	r.items[r.head] = item
	r.head = (r.head + 1) % r.cap
	if r.count < r.cap {
		r.count++
	}
	r.mu.Unlock()
}

func (r *spanRing) Shutdown(context.Context) error   { return nil }
func (r *spanRing) ForceFlush(context.Context) error { return nil }

func (r *spanRing) Recent(limit int, errorsOnly bool) []SpanItem {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.count == 0 || limit == 0 {
		return []SpanItem{}
	}
	if limit < 0 || limit > r.count {
		limit = r.count
	}
	out := make([]SpanItem, 0, limit)
	for i := range r.count {
		idx := (r.head - 1 - i + r.cap) % r.cap
		item := r.items[idx]
		if errorsOnly && item.Status != "error" {
			continue
		}
		out = append(out, cloneSpanItem(item))
		if len(out) == limit {
			break
		}
	}
	return out
}

// Trace returns matching spans in chronological order (oldest first) for traceID and/or turn.
func (r *spanRing) Trace(traceID string, turn int64) []SpanItem {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.count == 0 || (traceID == "" && turn <= 0) {
		return []SpanItem{}
	}
	out := make([]SpanItem, 0)
	for i := range r.count {
		idx := (r.head - r.count + i + r.cap) % r.cap
		item := r.items[idx]
		if traceID != "" && item.TraceID != traceID {
			continue
		}
		if turn > 0 && item.Turn != turn {
			continue
		}
		out = append(out, cloneSpanItem(item))
	}
	return out
}

func cloneSpanItem(item SpanItem) SpanItem {
	if len(item.Attributes) > 0 {
		item.Attributes = maps.Clone(item.Attributes)
	}
	if len(item.Events) > 0 {
		evs := slices.Clone(item.Events)
		for i := range evs {
			if len(evs[i].Attributes) > 0 {
				evs[i].Attributes = maps.Clone(evs[i].Attributes)
			}
		}
		item.Events = evs
	}
	return item
}

func convertSpan(s sdktrace.ReadOnlySpan) SpanItem {
	sc := s.SpanContext()
	parent := ""
	if p := s.Parent(); p.IsValid() {
		parent = p.SpanID().String()
	}
	status, errMsg := spanStatus(s)
	attrs := make(map[string]string, len(s.Attributes()))
	for _, a := range s.Attributes() {
		attrs[string(a.Key)] = a.Value.String()
	}
	if len(attrs) == 0 {
		attrs = nil
	}
	return SpanItem{
		TraceID:      sc.TraceID().String(),
		SpanID:       sc.SpanID().String(),
		ParentSpanID: parent,
		Name:         s.Name(),
		Kind:         s.SpanKind().String(),
		Turn:         parseTurnAttr(attrs),
		StartedAt:    s.StartTime().UTC().Format(time.RFC3339Nano),
		DurationMs:   max(s.EndTime().Sub(s.StartTime()).Milliseconds(), 0),
		Status:       status,
		Error:        errMsg,
		Attributes:   attrs,
		Events:       convertSpanEvents(s.Events()),
	}
}
