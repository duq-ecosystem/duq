package install

import (
	"context"
	"errors"
	"fmt"
	"os/exec"

	channeladapter "github.com/duq-ecosystem/duq/internal/channel/adapter"
	"github.com/duq-ecosystem/duq/internal/channel/registry"
	"github.com/duq-ecosystem/duq/internal/install/screen"
)

// channel offers the channel adapters that implement the pairing, each with its description, and returns the chosen
// one's name.
func (c *config) channel(ctx context.Context) (string, error) {
	var options []screen.Option
	for _, name := range registry.Names() {
		adapter, err := registry.Get(name)
		if err != nil {
			return "", err
		}
		if adapter.Install != nil {
			options = append(options, screen.Option{Name: name, Description: adapter.Install.Description})
		}
	}
	return c.o.Screen.Choose(ctx, "Channel", options)
}

// errNoPairing is the error of a default channel whose adapter does not implement the pairing.
var errNoPairing = errors.New("the channel does not implement the pairing")

// pairingOf returns how the owner is paired in the channel name, which must implement the pairing to be the default
// channel.
func pairingOf(name string) (*channeladapter.Install, error) {
	adapter, err := registry.Get(name)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", keyDefaultChannel, err)
	}
	if adapter.Install == nil {
		return nil, fmt.Errorf("%s: %s: %w", keyDefaultChannel, name, errNoPairing)
	}
	return adapter.Install, nil
}

// keepCredential hands the credential of the default channel to keep, unless kept says that the store of secrets
// holds one the platform accepts: the adapter's variable of the installer's environment, or else the answer to the
// adapter's question that its check accepts; value returns another variable of the configuration.
func keepCredential(ctx context.Context, o Options, credential channeladapter.Credential, value func(context.Context, string) (string, error),
	kept bool, keep func(context.Context, string) error,
) error {
	if kept {
		return nil
	}
	answer, ok := o.Env(credential.Variable)
	if !ok || answer == "" {
		question := screen.Question{Title: credential.Title, Description: credential.Description, Prompt: credential.Prompt}
		var err error
		answer, err = o.Screen.Ask(ctx, question, func(ctx context.Context, answer string) (string, error) {
			if reason, refused, err := credential.Check(ctx, answer, value, o.Transport); refused || err != nil {
				return reason, err
			}
			return "", nil
		})
		if err != nil {
			return err
		}
	}
	return keep(ctx, answer)
}

// handOver returns the command that hands credential to duq credential in the core's container, on its standard input.
func handOver(ctx context.Context, o Options, credential string) *exec.Cmd {
	return inCore(ctx, o, credential, "credential")
}
