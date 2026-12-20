package connectors

import (
	"context"
	"sync"

	"github.com/duq-ecosystem/duq/internal/connectors/mcp"
)

// keyedLock holds a lock of one slot for every name. A lock is never deleted, so that a waiter on it and a newcomer
// hold the same one: it keeps one small lock for every name used in the process. A slot is a channel, so that a
// waiter is durably blocked in a bubble of testing/synctest.
type keyedLock struct {
	mu    sync.Mutex
	locks map[string]chan struct{}
}

// under runs f holding the lock of name, and returns the error of ctx when ctx ends while it waits for the lock.
func (k *keyedLock) under(ctx context.Context, name string, f func() error) error {
	lock := k.lock(name)
	select {
	case lock <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-lock }()
	return f()
}

// lock returns the lock of name.
func (k *keyedLock) lock(name string) chan struct{} {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.locks == nil {
		k.locks = map[string]chan struct{}{}
	}
	lock, ok := k.locks[name]
	if !ok {
		lock = make(chan struct{}, 1)
		k.locks[name] = lock
	}
	return lock
}

// flights holds the renewal of the sign-in of each connector in flight, so that the sessions that find its token
// expired at once make one request.
type flights struct {
	mu    sync.Mutex
	under map[string]*flight
}

// flight is a renewal in flight: done is closed when it ended with grant and err.
type flight struct {
	done  chan struct{}
	grant mcp.Grant
	err   error
}

// join returns the renewal of name in flight, or a new one, and reports whether it is new: a new one is the caller's
// to make and to land.
func (f *flights) join(name string) (*flight, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if fl, ok := f.under[name]; ok {
		return fl, false
	}
	if f.under == nil {
		f.under = map[string]*flight{}
	}
	fl := &flight{done: make(chan struct{})}
	f.under[name] = fl
	return fl, true
}

// land ends the renewal fl of name with the grant and err, and forgets it.
func (f *flights) land(name string, fl *flight, grant mcp.Grant, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.under, name)
	fl.grant, fl.err = grant, err
	close(fl.done)
}
