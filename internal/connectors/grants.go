package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"sync"

	"github.com/duq-ecosystem/duq/internal/connectors/mcp"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// keyedLock holds a lock of one slot for every name. A lock is never deleted, so that a waiter on it and a newcomer
// hold the same one: it keeps one small lock for every name used in the process. A slot is a channel, so that a
// waiter is durably blocked in a bubble of testing/synctest.
type keyedLock struct {
	mu    sync.Mutex
	locks map[string]chan struct{}
}

// under runs f holding the lock of name.
func (k *keyedLock) under(name string, f func() error) error {
	lock := k.lock(name)
	lock <- struct{}{}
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

// grants keeps what Duq holds of each connector in the store of secrets, its keys and its sign-in, and holds the
// lock of each connector, under which every change of a connector, of its tools and of its secrets runs.
type grants struct {
	store   Store
	secrets secrets.Store
	locks   keyedLock
}

// under runs f under the lock of the connector name.
func (g *grants) under(name string, f func() error) error {
	return g.locks.under(name, f)
}

// kept returns the kept grant of the connector name, or nil when none is kept.
func (g *grants) kept(ctx context.Context, name string) (*mcp.Grant, error) {
	value, err := g.secrets.Get(ctx, grantName(name))
	switch {
	case errors.Is(err, secrets.ErrNotFound):
		return nil, nil
	case err != nil:
		return nil, err
	}
	var kept mcp.Grant
	if err := json.Unmarshal([]byte(value), &kept); err != nil {
		return nil, err
	}
	return &kept, nil
}

// of returns the grants of the sign-in to the server of the connector name.
func (g *grants) of(name string) mcp.Grants {
	return grantOf{grants: g, name: name}
}

// grantOf is the grant of the sign-in of one connector.
type grantOf struct {
	grants *grants
	name   string
}

// Update changes the kept grant of the connector under its lock. A grant of a connector that is removed is not kept:
// the store's ErrNotFound is the error.
func (o grantOf) Update(ctx context.Context, change func(kept *mcp.Grant) (*mcp.Grant, error)) error {
	g := o.grants
	return g.under(o.name, func() error {
		kept, err := g.kept(ctx, o.name)
		if err != nil {
			return err
		}
		next, err := change(kept)
		if err != nil || next == nil {
			return err
		}
		if _, err := g.store.Get(ctx, o.name); err != nil {
			return err
		}
		value, err := json.Marshal(next) //nolint:gosec // G117: the grant goes into the store of secrets, sealed.
		if err != nil {
			return err
		}
		return g.secrets.Put(ctx, grantName(o.name), string(value))
	})
}

// drop deletes the connector name, its tools, its keys and its sign-in under the connector's lock. The secrets are
// deleted whatever the store answered; a connector already removed is no error.
func (g *grants) drop(ctx context.Context, name string) error {
	return g.under(name, func() error {
		err := g.store.Remove(ctx, name)
		if errors.Is(err, ErrNotFound) {
			err = nil
		}
		return errors.Join(err, g.secrets.Delete(ctx, secretName(name)), g.secrets.Delete(ctx, grantName(name)))
	})
}

// grantName returns the name of the secret of the sign-in of the connector name in the store of secrets.
func grantName(name string) string {
	return "oauth/" + name
}

// secretName returns the name of the secret of the keys of the connector name in the store of secrets.
func secretName(name string) string {
	return "connector/" + name
}
