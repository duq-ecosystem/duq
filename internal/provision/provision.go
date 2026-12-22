// Package provision is what the core's commands keep for an installation: the credential of the default channel and
// the hash of a node's key in the store of secrets, and the sign-in of the engine until the provider accepts it.
package provision

import (
	"context"
	"errors"

	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"

	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// ErrEmptyCredential is the error of a credential that is empty.
var ErrEmptyCredential = errors.New("the credential is empty")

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
		return ErrEmptyCredential
	}
	return store.Put(ctx, secrets.Channel(name), credential)
}

// NodeKey keeps in store the hash of key, the key of the node name.
func NodeKey(ctx context.Context, store secrets.Store, name nodes.Name, key nodes.Key) error {
	return store.Put(ctx, secrets.Node(name.String()), key.Hash())
}

// Screen is Duq's screen of an engine's sign-in: the dialogue of each attempt and the refusal of the one before.
type Screen interface {
	engineadapter.Dialogue
	// Refused shows the text of an attempt the runtime or the provider refused, above the next attempt.
	Refused(ctx context.Context, text string) error
}

// SignIn runs attempts of login through s until one ends otherwise than refused. The text of a refused attempt is
// shown on s, and the next attempt starts.
func SignIn(ctx context.Context, s Screen, login func(context.Context, engineadapter.Dialogue) error) error {
	for {
		err := login(ctx, s)
		var refusal engineadapter.RefusalError
		if !errors.As(err, &refusal) {
			return err
		}
		if err := s.Refused(ctx, refusal.Error()); err != nil {
			return err
		}
	}
}
