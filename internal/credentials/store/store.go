// Package store keeps what the sign-in of an engine without a runtime hands to Duq as one row of the store of secrets.
package store

import (
	"context"
	"errors"

	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// Credentials are the engine's credentials as one row of the store of secrets.
type Credentials struct {
	store secrets.Store
	name  string
}

var _ engine.Credentials = (*Credentials)(nil)

// New returns the credentials of the engine adapter named adapter in store, under engine/<adapter>.
func New(store secrets.Store, adapter string) *Credentials {
	return &Credentials{store: store, name: secrets.Engine(adapter)}
}

// Load returns the kept secret and whether there is one.
func (c *Credentials) Load(ctx context.Context) (string, bool, error) {
	secret, err := c.store.Get(ctx, c.name)
	switch {
	case errors.Is(err, secrets.ErrNotFound):
		return "", false, nil
	case err != nil:
		return "", false, err
	}
	return secret, true, nil
}

// Save keeps the secret in place of the one kept.
func (c *Credentials) Save(ctx context.Context, secret string) error {
	return c.store.Put(ctx, c.name, secret)
}

// Remove removes the kept secret.
func (c *Credentials) Remove(ctx context.Context) error {
	return c.store.Delete(ctx, c.name)
}
