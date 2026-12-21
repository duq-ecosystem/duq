package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/duq-ecosystem/duq/internal/channel"
	channeladapter "github.com/duq-ecosystem/duq/internal/channel/adapter"
	"github.com/duq-ecosystem/duq/internal/environment"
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
	adapter, err := p.open.channels(cfg.DefaultChannel)
	if err != nil {
		return "", channeladapter.Adapter{}, fmt.Errorf("DUQ_DEFAULT_CHANNEL: no channel named %q is run by the core", cfg.DefaultChannel)
	}
	return cfg.DefaultChannel, adapter, nil
}

// defaultChannel builds the channel named name through its adapter, from the adapter's own variables of the
// environment lookup returns and the credential kept in store, with its calls through transport.
func defaultChannel(ctx context.Context, name string, adapter channeladapter.Adapter, lookup func(string) (string, bool),
	store secrets.Store, transport http.RoundTripper, log *slog.Logger,
) (channel.Channel, error) {
	credential, err := store.Get(ctx, secrets.Channel(name))
	if errors.Is(err, secrets.ErrNotFound) {
		return nil, fmt.Errorf("the channel %s has no credential; run the install command on the server", name)
	}
	if err != nil {
		return nil, err
	}
	return adapter.New(lookup, credential, transport, log)
}
