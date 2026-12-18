// Package secrets is the port of the store of the keys Duq presents to the outside itself. A secret is named
// <kind>/<name>.
package secrets

import (
	"context"
	"errors"
)

// ErrNotFound is the error of a secret the store does not hold.
var ErrNotFound = errors.New("no such secret")

// Store keeps the secrets.
type Store interface {
	// Get returns the value of the secret name, or ErrNotFound when the store does not hold it.
	Get(ctx context.Context, name string) (string, error)
	// Put keeps value as the secret name, replacing an older one.
	Put(ctx context.Context, name, value string) error
	// Delete removes the secret name; it is no error when the store does not hold it.
	Delete(ctx context.Context, name string) error
}
