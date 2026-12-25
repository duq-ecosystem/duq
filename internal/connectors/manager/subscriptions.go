package manager

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"

	"github.com/cenkalti/backoff/v5"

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

var (
	errSessionEnded = errors.New("the session of the subscriptions ended")
	errNoUpdates    = errors.New("the server tells of no update of a resource")
)

// runWatcher keeps Duq subscribed to the resources of the server of c until ctx ends: a session that ended, or a
// server that does not answer, is met by another session after a pause, which grows from failure to failure. It gives
// up on a server that has no subscriptions, and on one that refused Duq, which is watched again once it is signed in to.
func (m *Manager) runWatcher(ctx context.Context, c connectors.Connector) {
	pauses := backoff.NewExponentialBackOff()
	_, _ = backoff.Retry(ctx, func() (struct{}, error) { //nolint:errcheck // it ends with ctx or for good, as said above
		return struct{}{}, m.watch(ctx, c, pauses.Reset)
	}, backoff.WithBackOff(pauses), backoff.WithMaxElapsedTime(0))
}

// watch subscribes to every resource of the server of c, calls subscribed, and tells of their updates until the
// session ends. It always returns an error, a permanent one when there is nothing to wait for.
func (m *Manager) watch(ctx context.Context, c connectors.Connector, subscribed func()) error {
	held, failed, err := m.session(ctx, c)
	if err := unheard(failed, err); err != nil {
		return err
	}
	session, ok := held.session.(connectors.Resources)
	if !ok || session.Updated() == nil {
		return backoff.Permanent(errNoUpdates)
	}
	resources, failed, err := session.Resources(ctx)
	if err := unheard(failed, err); err != nil {
		return err
	}
	for _, r := range resources {
		failed, err := session.Subscribe(ctx, r.URI)
		if err := unheard(failed, err); err != nil {
			return err
		}
		m.emitResource(ctx, c.Name, session, r.URI)
	}
	subscribed()
	for {
		select {
		case uri := <-session.Updated():
			m.emitResource(ctx, c.Name, session, uri)
		case <-held.session.Ended():
			return errSessionEnded
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// unheard returns the error of a request to a server, a permanent one when the server refused Duq.
func unheard(failed connectors.Failure, err error) error {
	switch {
	case err != nil:
		return err
	case failed.Refused:
		return backoff.Permanent(failed.Cause)
	default:
		return failed.Cause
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
