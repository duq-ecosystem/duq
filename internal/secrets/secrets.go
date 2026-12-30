// Package secrets is the port of the store of the keys Duq presents to the outside itself. A secret is named
// <kind>/<name>.
package secrets

import (
	"context"
	"errors"
	"strings"
)

// ErrNotFound is the error of a secret the store does not hold.
var ErrNotFound = errors.New("no such secret")

// ErrNoConnector is the error of a secret of a connector the store of connectors does not keep.
var ErrNoConnector = errors.New("the connector of the secret is not kept")

// The kinds of the secrets of a connector.
const (
	connectorKind = "connector/"
	oauthKind     = "oauth/"
)

// Name is the name of a secret, <kind>/<name>. Only Channel, Engine, Node, Nest, NodesTLS, Hub, Connector, OAuth and
// OAuthProvider build one.
type Name struct{ text string }

// String returns the text of the name, <kind>/<name>.
func (n Name) String() string { return n.text }

// Of returns the identity of the connector n is a secret of, and whether it is a secret of one: a name Connector or
// OAuth built.
func (n Name) Of() (connector string, ok bool) {
	for _, kind := range []string{connectorKind, oauthKind} {
		if id, ok := strings.CutPrefix(n.text, kind); ok {
			return id, true
		}
	}
	return "", false
}

// Channel is the name of the credential of the channel adapter.
func Channel(adapter string) Name { return Name{text: "channel/" + adapter} }

// Engine is the name of the sign-in of the engine adapter without a runtime.
func Engine(adapter string) Name { return Name{text: "engine/" + adapter} }

// Node is the name of the hash of the key of the node name.
func Node(name string) Name { return Name{text: "node/" + name} }

// Nest is the name of the hash of the key of the server's nest daemon.
func Nest() Name { return Name{text: "nest/key"} }

// NodesTLS is the name of the sealed ECDSA P-256 TLS certificate and keypair for the nodes listener.
func NodesTLS() Name { return Name{text: "tls/nodes"} }

// Hub is the name of the peer API key issued by duq-hub for this installation.
func Hub() Name { return Name{text: "hub/peer"} }

// Connector is the name of the values of the secret headers of the connector of the identity id, which the store of
// connectors gives to one connector and never again.
func Connector(id string) Name { return Name{text: connectorKind + id} }

// OAuth is the name of the sign-in to the connector of the identity id.
func OAuth(id string) Name { return Name{text: oauthKind + id} }

// OAuthProvider is the name of the shared multi-account sign-ins of the pre-registered OAuth provider id.
func OAuthProvider(id string) Name { return Name{text: "oauth-provider/" + id} }

// Store keeps the secrets. A secret of a connector is held only while the store of connectors keeps the connector: the
// removal of the connector removes it.
type Store interface {
	// Get returns the value of the secret name, or ErrNotFound when the store does not hold it.
	Get(ctx context.Context, name Name) (string, error)
	// Put keeps value as the secret name, replacing an older one; it keeps nothing and returns ErrNoConnector when
	// name is a secret of a connector that is not kept.
	Put(ctx context.Context, name Name, value string) error
	// Delete removes the secret name; it is no error when the store does not hold it.
	Delete(ctx context.Context, name Name) error
}
