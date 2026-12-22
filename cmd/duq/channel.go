package main

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"slices"

	"github.com/duq-ecosystem/duq/internal/channel"
	channeladapter "github.com/duq-ecosystem/duq/internal/channel/adapter"
	"github.com/duq-ecosystem/duq/internal/environment"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/provision"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// channelConfig names the default channel: the one the core runs, and the one the owner is paired and greeted in.
type channelConfig struct {
	DefaultChannel string `env:"DUQ_DEFAULT_CHANNEL,required,notEmpty"`
}

// channelAdapters returns the name of the channel DUQ_DEFAULT_CHANNEL names and the registered channel adapters by
// name, among which it is.
func (p program) channelAdapters() (string, map[string]channeladapter.Adapter, error) {
	var cfg channelConfig
	if err := environment.Parse(p.env, &cfg); err != nil {
		return "", nil, err
	}
	adapters := p.open.channels(p.open.transport)
	if _, err := channeladapter.Named(adapters, cfg.DefaultChannel); err != nil {
		return "", nil, fmt.Errorf("%s: %w", environment.Name(func(c *channelConfig) *string { return &c.DefaultChannel }), err)
	}
	return cfg.DefaultChannel, adapters, nil
}

// channelAdapter returns the name of the channel DUQ_DEFAULT_CHANNEL names and its adapter.
func (p program) channelAdapter() (string, channeladapter.Adapter, error) {
	name, adapters, err := p.channelAdapters()
	return name, adapters[name], err
}

// addedChannels builds the channels the core runs and has the platform of each accept its credential. The default
// channel, named name, is the first, built and refused as defaultChannel does. Then, in the order of their names,
// comes every other channel of adapters that is added: store keeps its credential and the owner has an account in it.
// An added channel that cannot be built, or whose credential its platform refuses, is an error that names it.
func addedChannels(ctx context.Context, name string, adapters map[string]channeladapter.Adapter, lookup func(string) (string, bool),
	db database, log *slog.Logger,
) ([]channel.Channel, error) {
	ch, err := defaultChannel(ctx, name, adapters[name], lookup, db.secrets, log)
	if err != nil {
		return nil, err
	}
	if err := ch.Check(ctx); err != nil {
		return nil, err
	}
	_, accounts, _, err := db.identity.Owner(ctx)
	if err != nil {
		return nil, err
	}
	channels := []channel.Channel{ch}
	for _, other := range slices.Sorted(maps.Keys(adapters)) {
		if other == name || !slices.ContainsFunc(accounts, func(a identity.Account) bool { return a.Channel == other }) {
			continue
		}
		credential, kept, err := provision.Credential(ctx, db.secrets, other)
		if err != nil {
			return nil, err
		}
		if !kept {
			continue
		}
		added, err := adapters[other].New(lookup, credential, log)
		if err == nil {
			err = added.Check(ctx)
		}
		if err != nil {
			return nil, fmt.Errorf("the channel %s: %w", other, err)
		}
		channels = append(channels, added)
	}
	return channels, nil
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
