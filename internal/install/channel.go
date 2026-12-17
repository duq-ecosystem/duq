package install

import (
	"context"
	"errors"
	"fmt"

	"github.com/duq-ecosystem/duq/internal/channel"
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
		if adapter.Pairing != nil {
			options = append(options, screen.Option{Name: name, Description: adapter.Pairing.Description})
		}
	}
	return c.o.Screen.Choose(ctx, "Channel", options)
}

// credentials returns the finders of the credential variables of the channels that implement the pairing.
func (c *config) credentials() (map[string]func(context.Context) (string, error), error) {
	finders := map[string]func(context.Context) (string, error){}
	for _, name := range registry.Names() {
		adapter, err := registry.Get(name)
		if err != nil {
			return nil, err
		}
		if adapter.Pairing == nil {
			continue
		}
		credential := adapter.Pairing.Credential
		finders[credential.Variable] = func(ctx context.Context) (string, error) { return c.credential(ctx, name, credential) }
	}
	return finders, nil
}

// credential asks for the credential of the channel name with its adapter's question until its adapter's check
// accepts the answer, when name is the default channel; otherwise the credential takes its value of .env.example.
func (c *config) credential(ctx context.Context, name string, credential channel.Credential) (string, error) {
	chosen, err := c.value(ctx, keyDefaultChannel)
	if err != nil {
		return "", err
	}
	if chosen != name {
		return c.example[credential.Variable], nil
	}
	question := screen.Question{Title: credential.Title, Description: credential.Description, Prompt: credential.Prompt}
	return c.o.Screen.Ask(ctx, question, func(ctx context.Context, answer string) (string, error) {
		return credential.Check(ctx, answer, c.value)
	})
}

// errNoPairing is the error of a default channel whose adapter does not implement the pairing.
var errNoPairing = errors.New("the channel does not implement the pairing")

// pairingOf returns how the owner is paired in the channel name, which must implement the pairing to be the default
// channel.
func pairingOf(name string) (*channel.Install, error) {
	adapter, err := registry.Get(name)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", keyDefaultChannel, err)
	}
	if adapter.Pairing == nil {
		return nil, fmt.Errorf("%s: %s: %w", keyDefaultChannel, name, errNoPairing)
	}
	return adapter.Pairing, nil
}
