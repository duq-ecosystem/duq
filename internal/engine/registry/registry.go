// Package registry lists the engine adapters by name. An adapter is added by one line in adapters.
package registry

import (
	"fmt"
	"maps"
	"slices"

	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/antigravity"
	"github.com/duq-ecosystem/duq/internal/engine/claude"
	"github.com/duq-ecosystem/duq/internal/engine/native"
)

// adapters returns the engine adapters by name.
func adapters() map[string]engine.Adapter {
	return map[string]engine.Adapter{
		"antigravity": antigravity.Adapter(),
		"claude":      claude.Adapter(),
		"native":      native.Adapter(),
	}
}

// Get returns the adapter registered under name.
func Get(name string) (engine.Adapter, error) {
	adapter, ok := adapters()[name]
	if !ok {
		return engine.Adapter{}, fmt.Errorf("no engine adapter named %q", name)
	}
	return adapter, nil
}

// Names returns the names of the registered adapters, sorted.
func Names() []string {
	return slices.Sorted(maps.Keys(adapters()))
}
