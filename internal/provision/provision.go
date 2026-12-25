// Package provision is what the core's commands keep for an installation: the credential of the default channel and
// the hash of a node's key in the store of secrets, and the sign-in of the engine.
package provision

import (
	"context"
	"errors"

	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"

	"github.com/duq-ecosystem/duq/internal/nest"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// Credential returns the credential store keeps for the channel named name, and whether one is kept.
func Credential(ctx context.Context, store secrets.Store, name string) (credential string, kept bool, err error) {
	credential, err = store.Get(ctx, secrets.Channel(name))
	if errors.Is(err, secrets.ErrNotFound) {
		return "", false, nil
	}
	return credential, err == nil, err
}

// CredentialAccepted reports whether store keeps a credential of the channel named name and check, the channel's
// check with its platform, accepts it.
func CredentialAccepted(ctx context.Context, store secrets.Store, name string,
	check func(ctx context.Context, credential string) (string, error),
) (bool, error) {
	credential, kept, err := Credential(ctx, store, name)
	if !kept {
		return false, err
	}
	refusal, err := check(ctx, credential)
	return refusal == "", err
}

// KeepCredential keeps credential, which must not be empty, as the credential of the channel named name in store.
func KeepCredential(ctx context.Context, store secrets.Store, name, credential string) error {
	if credential == "" {
		return errors.New("the credential is empty")
	}
	return store.Put(ctx, secrets.Channel(name), credential)
}

// NodeKey keeps in store the hash of key, the key of the node name.
func NodeKey(ctx context.Context, store secrets.Store, name nodes.Name, key nodes.Key) error {
	return store.Put(ctx, secrets.Node(name.String()), key.Hash())
}

// NestKey keeps in store the hash of key, the key of the server's nest daemon.
func NestKey(ctx context.Context, store secrets.Store, key nest.Key) error {
	return store.Put(ctx, secrets.Nest(), key.Hash())
}

// Screen is Duq's screen of an engine's sign-in: the dialogue of its question and check, and the steps of a runtime's
// own sign-in.
type Screen interface {
	engineadapter.Dialogue
	// Steps shows, before a runtime's own sign-in, what its screen asks of the owner.
	Steps(steps []string) error
}

// SignIn signs the engine of adapter in with cfg: it shows on s the steps the adapter declares of its runtime's own
// sign-in and runs that sign-in once on the owner's terminal, for an adapter that has one, then asks and checks on s
// what Duq itself asks, where a refused answer is asked again by the question.
func SignIn(ctx context.Context, s Screen, adapter engineadapter.Adapter, cfg engineadapter.Config, owner engineadapter.Terminal) error {
	if adapter.RuntimeSignIn != nil {
		if err := s.Steps(adapter.RuntimeSignInSteps); err != nil {
			return err
		}
		if err := adapter.RuntimeSignIn(ctx, cfg, owner); err != nil {
			return err
		}
	}
	return adapter.Login(ctx, cfg, s)
}
