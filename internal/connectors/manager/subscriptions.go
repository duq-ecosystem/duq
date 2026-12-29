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

// watchers are the watches of the connected connectors, one for each, by the identity of the connector.
type watchers struct {
	mu     sync.Mutex
	cancel map[string]context.CancelFunc
	// watch starts the watch of a connector and returns its end; it is nil before start and after stopAll.
	watch func(connectors.Connector) context.CancelFunc
}

func newWatchers() *watchers {
	return &watchers{cancel: map[string]context.CancelFunc{}}
}

// start has every connector added from now on watched by run until ctx ends.
func (w *watchers) start(ctx context.Context, run func(context.Context, connectors.Connector)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.watch = func(c connectors.Connector) context.CancelFunc {
		ctx, cancel := context.WithCancel(ctx)
		go run(ctx, c)
		return cancel
	}
}

// add watches c, in place of the watch it had.
func (w *watchers) add(c connectors.Connector) {
	w.stop(c.ID)
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.watch != nil {
		w.cancel[c.ID] = w.watch(c)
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

// stopAll ends every watch, and none is added after it.
func (w *watchers) stopAll() {
	w.mu.Lock()
	all := w.cancel
	w.watch = nil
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

// watch subscribes to every resource of the server of c, calls subscribed, and tells of their updates and newly
// added resources until the session ends or an update cannot be read, which the next watch reads again. It always
// returns an error, a permanent one when there is nothing to wait for.
func (m *Manager) watch(ctx context.Context, c connectors.Connector, subscribed func()) error {
	held, failed, err := m.session(ctx, c)
	if err := unheard(failed, err); err != nil {
		return err
	}
	session, ok := held.session.(connectors.Resources)
	if !ok || session.Updated() == nil {
		return backoff.Permanent(errNoUpdates)
	}
	seen := map[string]bool{}
	changed, err := m.syncResources(ctx, c.Name, held.session, session, seen)
	if err != nil {
		return err
	}
	subscribed()
	for {
		select {
		case uri := <-session.Updated():
			if err := m.emitResource(ctx, c.Name, session, uri); err != nil {
				return err
			}
		case <-changed:
			changed, err = m.syncResources(ctx, c.Name, held.session, session, seen)
			if err != nil {
				return err
			}
		case <-held.session.Ended():
			return errSessionEnded
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (m *Manager) syncResources(
	ctx context.Context,
	name string,
	raw connectors.Session,
	session connectors.Resources,
	seen map[string]bool,
) (<-chan struct{}, error) {
	changed := resourcesChangedOf(raw)
	resources, failed, err := session.Resources(ctx)
	if err := unheard(failed, err); err != nil {
		return nil, err
	}
	for _, r := range resources {
		if seen[r.URI] {
			continue
		}
		failed, err := session.Subscribe(ctx, r.URI)
		if err := unheard(failed, err); err != nil {
			return nil, err
		}
		seen[r.URI] = true
		_ = m.emitResource(ctx, name, session, r.URI) //nolint:errcheck // a resource that cannot be read leaves the others heard
	}
	return changed, nil
}

func resourcesChangedOf(s connectors.Session) <-chan struct{} {
	if rc, ok := s.(connectors.ResourcesChanged); ok {
		return rc.ResourcesChanged()
	}
	return nil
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

const maxResourcePages = 16

// emitResource reads the resource uri (draining bounded has_more pages) and tells of what it holds, unless it holds nothing.
func (m *Manager) emitResource(ctx context.Context, name string, resSess connectors.Resources, uri string) error {
	for range maxResourcePages {
		content, failed, err := resSess.ReadResource(ctx, uri)
		if err := unheard(failed, err); err != nil {
			return err
		}
		if !isEmptySignal(content.Text) {
			m.signal(ctx, name, uri, content.Text)
		}
		if !hasMoreSignalPages(content.Text) {
			break
		}
	}
	return nil
}

func hasMoreSignalPages(text string) bool {
	trimmed := strings.TrimSpace(text)
	if !strings.HasPrefix(trimmed, "{") {
		return false
	}
	var page struct {
		HasMore bool `json:"has_more"`
	}
	return json.Unmarshal([]byte(trimmed), &page) == nil && page.HasMore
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
