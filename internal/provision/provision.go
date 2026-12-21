// Package provision is what the core's commands keep for an installation: the credential of the default channel and
// the hash of a node's key in the store of secrets, and the sign-in of the engine until the provider accepts it.
package provision

import (
	"context"
	"errors"
	"fmt"

	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"

	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// ErrEmptyCredential is the error of a credential that is empty.
var ErrEmptyCredential = errors.New("the credential is empty")

// ErrNodeKeyForm is the error of a node's key that is not nodes.KeyDigits hexadecimal digits.
var ErrNodeKeyForm = fmt.Errorf("the node's key is not %d hexadecimal digits", nodes.KeyDigits)

// CredentialAccepted reports whether store keeps a credential of the channel named name and check, the channel's
// check with its platform, accepts it.
func CredentialAccepted(ctx context.Context, store secrets.Store, name string,
	check func(ctx context.Context, credential string) (string, error),
) (bool, error) {
	credential, err := store.Get(ctx, secrets.Channel(name))
	switch {
	case errors.Is(err, secrets.ErrNotFound):
		return false, nil
	case err != nil:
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

// NodeKey keeps in store the hash of key, the key of the node name; a name outside the node name pattern and a key
// that is not nodes.KeyDigits hexadecimal digits are refused.
func NodeKey(ctx context.Context, store secrets.Store, name, key string) error {
	switch {
	case !nodes.ValidName(name):
		return nodes.ErrInvalidName
	case !nodes.ValidKey(key):
		return ErrNodeKeyForm
	}
	return store.Put(ctx, secrets.Node(name), nodes.KeyHash(key))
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
