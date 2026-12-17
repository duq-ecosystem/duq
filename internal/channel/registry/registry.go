// Package registry lists the channel adapters by name. An adapter is added by one line in adapters.
package registry

import (
	"fmt"
	"maps"
	"slices"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/telegram"
)

// adapters returns the channel adapters by name.
func adapters() map[string]channel.Adapter {
	return map[string]channel.Adapter{
		telegram.Name: telegram.Adapter(),
	}
}

// Get returns the adapter registered under name.
func Get(name string) (channel.Adapter, error) {
	adapter, ok := adapters()[name]
	if !ok {
		return channel.Adapter{}, fmt.Errorf("no channel adapter named %q", name)
	}
	return adapter, nil
}

// Names returns the names of the registered adapters, sorted.
func Names() []string {
	return slices.Sorted(maps.Keys(adapters()))
}
