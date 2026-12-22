package main

import (
	"context"
	"fmt"
	"log/slog"

	channeladapter "github.com/duq-ecosystem/duq/internal/channel/adapter"
	"github.com/duq-ecosystem/duq/internal/environment"
	"github.com/duq-ecosystem/duq/internal/provision"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// channelConfig names the default channel: the one the core runs, and the one the owner is paired and greeted in.
type channelConfig struct {
	DefaultChannel string `env:"DUQ_DEFAULT_CHANNEL,required,notEmpty"`
}

// channelAdapter returns the name of the channel DUQ_DEFAULT_CHANNEL names and its adapter.
func (p program) channelAdapter() (string, channeladapter.Adapter, error) {
	var cfg channelConfig
	if err := environment.Parse(p.env, &cfg); err != nil {
		return "", channeladapter.Adapter{}, err
	}
	adapter, err := p.open.channels(cfg.DefaultChannel, p.open.transport)
	if err != nil {
		return "", channeladapter.Adapter{}, fmt.Errorf("%s: %w", environment.Name(func(c *channelConfig) *string { return &c.DefaultChannel }), err)
	}
	return cfg.DefaultChannel, adapter, nil
}

// defaultChannel builds the channel named name through its adapter, from the adapter's own variables of the
// environment lookup returns and the credential kept in store.
func defaultChannel(ctx context.Context, name string, adapter channeladapter.Adapter, lookup func(string) (string, bool),
	store secrets.Store, log *slog.Logger,
) (channeladapter.Checked, error) {
	credential, kept, err := provision.Credential(ctx, store, name)
	if err != nil {
		return nil, err
	}
	if !kept {
		return nil, fmt.Errorf("the channel %s has no credential; run the install command on the server", name)
	}
	return adapter.New(lookup, credential, log)
}
