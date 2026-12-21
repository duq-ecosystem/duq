// Package secrets is the port of the store of the keys Duq presents to the outside itself. A secret is named
// <kind>/<name>.
package secrets

import (
	"context"
	"errors"
)

// KeySize is the number of bytes of the key the store seals its secrets under, given in twice as many hexadecimal
// digits.
const KeySize = 32

// ErrNotFound is the error of a secret the store does not hold.
var ErrNotFound = errors.New("no such secret")

// Channel is the name of the credential of the channel adapter.
func Channel(adapter string) string { return "channel/" + adapter }

// Engine is the name of the sign-in of the engine adapter without a runtime.
func Engine(adapter string) string { return "engine/" + adapter }

// Node is the name of the hash of the key of the node name.
func Node(name string) string { return "node/" + name }

// Connector is the name of the values of the secret headers of the connector name.
func Connector(name string) string { return "connector/" + name }

// OAuth is the name of the sign-in to the connector name.
func OAuth(name string) string { return "oauth/" + name }

// Store keeps the secrets.
type Store interface {
	// Get returns the value of the secret name, or ErrNotFound when the store does not hold it.
	Get(ctx context.Context, name string) (string, error)
	// Put keeps value as the secret name, replacing an older one.
	Put(ctx context.Context, name, value string) error
	// Delete removes the secret name; it is no error when the store does not hold it.
	Delete(ctx context.Context, name string) error
}
