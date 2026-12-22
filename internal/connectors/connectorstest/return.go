package connectorstest

import (
	"context"
	"errors"
	"sync"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// Return is the return of a sign-in in memory: the waits under way by their state, each handed what the test gives it
// once, as the hub's callback does.
type Return struct {
	// Refused, when not nil, is the error every wait ends with before it is held, as a hub that refuses it.
	Refused error
	mu      sync.Mutex
	waits   map[string]chan returned
	awaited int
}

// returned is what a wait is handed: an authorization, or the error it ends with.
type returned struct {
	authorization connectors.Authorization
	err           error
}

var _ connectors.Return = (*Return)(nil)

// NewReturn returns a return in memory without a wait.
func NewReturn() *Return {
	return &Return{waits: map[string]chan returned{}}
}

// Await holds the wait of the state, calls ready, and returns the error of ready or what Authorize, Refuse or Fail hand
// it, or the error of ctx when ctx ends first; the wait is then forgotten.
func (r *Return) Await(ctx context.Context, state string, ready func() error) (connectors.Authorization, error) {
	if r.Refused != nil {
		return connectors.Authorization{}, r.Refused
	}
	got := make(chan returned, 1)
	r.mu.Lock()
	r.awaited++
	if _, ok := r.waits[state]; ok {
		r.mu.Unlock()
		return connectors.Authorization{}, errors.New("a wait of the state is under way")
	}
	r.waits[state] = got
	r.mu.Unlock()
	g := returned{err: ready()}
	if g.err == nil {
		select {
		case g = <-got:
		case <-ctx.Done():
			g.err = ctx.Err()
		}
	}
	r.mu.Lock()
	if r.waits[state] == got {
		delete(r.waits, state)
	}
	r.mu.Unlock()
	return g.authorization, g.err
}

// Awaited returns how many waits were asked.
func (r *Return) Awaited() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.awaited
}

// Authorize hands the wait of the state, once, the authorization, and reports whether a wait of it was under way.
func (r *Return) Authorize(state string, a connectors.Authorization) bool {
	return r.hand(state, returned{authorization: a})
}

// Refuse hands the wait of the state, once, the error code and the description of the authorization server, and
// reports whether a wait of it was under way.
func (r *Return) Refuse(state, code, description string) bool {
	return r.hand(state, returned{err: connectors.RefusalError{Code: code, Description: description}})
}

// Fail ends the wait of the state, once, with the error err, as a hub that ends it, and reports whether a wait of it
// was under way.
func (r *Return) Fail(state string, err error) bool {
	return r.hand(state, returned{err: err})
}

// hand gives the wait of the state what it returns, once.
func (r *Return) hand(state string, g returned) bool {
	r.mu.Lock()
	got, ok := r.waits[state]
	delete(r.waits, state)
	r.mu.Unlock()
	if ok {
		got <- g
	}
	return ok
}
