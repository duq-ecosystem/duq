// Package store keeps what the sign-in of an engine without a runtime hands to Duq as one row of the store of secrets.
package store

import (
	"context"
	"errors"

	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// credentials are the engine's credentials as one row of the store of secrets.
type credentials struct {
	store secrets.Store
	name  string
}

// New returns the credentials of the engine adapter named engine in store, under engine/<engine>.
func New(store secrets.Store, engine string) adapter.Credentials {
	return &credentials{store: store, name: secrets.Engine(engine)}
}

// Load returns the kept secret and whether there is one.
func (c *credentials) Load(ctx context.Context) (string, bool, error) {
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
func (c *credentials) Save(ctx context.Context, secret string) error {
	return c.store.Put(ctx, c.name, secret)
}

// Remove removes the kept secret.
func (c *credentials) Remove(ctx context.Context) error {
	return c.store.Delete(ctx, c.name)
}
