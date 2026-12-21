// Package adapter is what a channel adapter declares to the composition root and the installer: how it is built and
// how it is offered and set up. The application does not import it.
package adapter

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/duq-ecosystem/duq/internal/channel"
)

// Adapter is one channel adapter.
type Adapter struct {
	// New returns the channel, configured from the adapter's own variables of the environment that lookup returns and
	// from its kept credential, without a call to the platform; its calls to the platform go through transport. An
	// error names the variable or the credential.
	New func(lookup func(key string) (string, bool), credential string, transport http.RoundTripper, log *slog.Logger) (Checked, error)
	// Install is what the installer needs to pair the owner in the channel and make it the default one; nil for an
	// adapter whose channel does not implement the pairing. With it, New returns a channel that is also a channel.Pairing.
	Install *Install
}

// Checked is a channel whose credential the composition root can check with its platform before it starts.
type Checked interface {
	channel.Channel
	// Check asks the platform whether it accepts the channel's credential: an error that is ErrRefused when it refuses
	// it, the error of the call for any other failure.
	Check(ctx context.Context) error
}

// ErrRefused is the error of a credential the platform refuses.
var ErrRefused = errors.New("the platform refuses the credential")

// Install is how the installer offers a channel and sets it up.
type Install struct {
	// Description is the channel's line in the menu: what it is and what it needs.
	Description string
	Credential  Credential
	Texts       Texts
}

// Credential is the secret the channel needs from the owner, kept in the store of secrets.
type Credential struct {
	// Variable is the variable under which the installer finds the credential in its own environment.
	Variable string
	// Title and Description are the question on a terminal; Prompt is the question as a line.
	Title       string
	Description string
	Prompt      string
	// Check returns the line to show when the platform refuses answer, empty when it accepts it, and an error when it
	// cannot tell. value returns another variable of the configuration.
	Check func(ctx context.Context, answer string, value func(ctx context.Context, key string) (string, error), transport http.RoundTripper) (reason string, err error)
}

// Texts are what the installer and the pairing say about the channel.
type Texts struct {
	// Link is the prompt of the pairing's link.
	Link string
	// Waiting is the line while the pairing waits for the owner.
	Waiting string
	// Written is the installer's closing line: where Duq has written to the owner.
	Written string
}
