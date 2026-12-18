package main

import (
	"fmt"
	"log/slog"
	"net/http"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/registry"
)

// channelConfig names the default channel: the one the core runs, and the one the owner is paired and greeted in.
type channelConfig struct {
	DefaultChannel string `env:"DUQ_DEFAULT_CHANNEL,required,notEmpty"`
}

// defaultChannel builds the channel DUQ_DEFAULT_CHANNEL names through its adapter, from the adapter's own variables of
// the environment lookup returns, with its calls through transport, and returns it with its adapter.
func defaultChannel(lookup func(string) (string, bool), transport http.RoundTripper, log *slog.Logger) (channel.Channel, channel.Adapter, error) {
	var cfg channelConfig
	if err := parse(lookup, &cfg); err != nil {
		return nil, channel.Adapter{}, err
	}
	adapter, err := registry.Get(cfg.DefaultChannel)
	if err != nil {
		return nil, channel.Adapter{}, fmt.Errorf("DUQ_DEFAULT_CHANNEL: no channel named %q is run by the core", cfg.DefaultChannel)
	}
	ch, err := adapter.New(lookup, transport, log)
	if err != nil {
		return nil, channel.Adapter{}, err
	}
	return ch, adapter, nil
}
