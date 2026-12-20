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

// fly returns the renewal of name in flight, or else starts renew as it, in a goroutine of its own that no caller
// waits for: each caller waits for done, or for the end of its own context.
func (f *flights) fly(name string, renew func() (mcp.Grant, error)) *flight {
	f.mu.Lock()
	defer f.mu.Unlock()
	if fl, ok := f.under[name]; ok {
		return fl
	}
	if f.under == nil {
		f.under = map[string]*flight{}
	}
	fl := &flight{done: make(chan struct{})}
	f.under[name] = fl
	go func() {
		g, err := renew()
		f.mu.Lock()
		defer f.mu.Unlock()
		delete(f.under, name)
		fl.grant, fl.err = g, err
		close(fl.done)
	}()
	return fl
}
