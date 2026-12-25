package manager

import (
	"context"
	"encoding/json"
	"strings"
	"sync"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

type watchers struct {
	mu     sync.Mutex
	cancel map[string]context.CancelFunc
	ch     chan connectors.Connector
}

func newWatchers() *watchers {
	return &watchers{cancel: map[string]context.CancelFunc{}, ch: make(chan connectors.Connector, 16)}
}

func (w *watchers) start(ctx context.Context, run func(context.Context, connectors.Connector)) {
	go func() {
		for {
			select {
			case c := <-w.ch:
				w.stop(c.ID)
				wctx, cancel := context.WithCancel(ctx)
				w.mu.Lock()
				w.cancel[c.ID] = cancel
				w.mu.Unlock()
				go run(wctx, c)
			case <-ctx.Done():
				w.stopAll()
				return
			}
		}
	}()
}

func (w *watchers) add(c connectors.Connector) {
	select {
	case w.ch <- c:
	default:
	}
}

func (w *watchers) stop(id string) {
	w.mu.Lock()
	cancel, ok := w.cancel[id]
	delete(w.cancel, id)
	w.mu.Unlock()
	if ok {
		cancel()
	}
}

func (w *watchers) stopAll() {
	w.mu.Lock()
	all := w.cancel
	w.cancel = map[string]context.CancelFunc{}
	w.mu.Unlock()
	for _, cancel := range all {
		cancel()
	}
}

func (m *Manager) runWatcher(ctx context.Context, c connectors.Connector) {
	for ctx.Err() == nil {
		held, failed, err := m.session(ctx, c)
		if failed.Occurred() || err != nil {
			return
		}
		resSess, ok := held.session.(connectors.Resources)
		if !ok || resSess.Updated() == nil {
			return
		}
		if !m.subscribeAndRead(ctx, c.Name, resSess, held.session.Ended()) {
			return
		}
		m.lists.drop(c.ID)
	}
}

func (m *Manager) subscribeAndRead(ctx context.Context, name string, resSess connectors.Resources, ended <-chan struct{}) bool {
	resources, failed, err := resSess.Resources(ctx)
	if failed.Occurred() || err != nil {
		return false
	}
	for _, r := range resources {
		if failed, err := resSess.Subscribe(ctx, r.URI); failed.Occurred() || err != nil {
			return false
		}
		m.emitResource(ctx, name, resSess, r.URI)
	}
	for {
		select {
		case uri, ok := <-resSess.Updated():
			if !ok {
				return true
			}
			m.emitResource(ctx, name, resSess, uri)
		case <-ended:
			return true
		case <-ctx.Done():
			return false
		}
	}
}

func (m *Manager) emitResource(ctx context.Context, name string, resSess connectors.Resources, uri string) {
	content, failed, err := resSess.ReadResource(ctx, uri)
	if failed.Occurred() || err != nil || isEmptySignal(content.Text) {
		return
	}
	m.signal(ctx, name, uri, content.Text)
}

func isEmptySignal(text string) bool {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return true
	}
	if strings.HasPrefix(trimmed, "{") {
		var feed struct {
			Items *[]json.RawMessage `json:"items"`
		}
		if err := json.Unmarshal([]byte(trimmed), &feed); err == nil && feed.Items != nil && len(*feed.Items) == 0 {
			return true
		}
	}
	return false
}
