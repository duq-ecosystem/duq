// Package registry lists the engine adapters by name. An adapter is added by one line in adapters.
package registry

import (
	"maps"
	"slices"

	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/antigravity"
	"github.com/duq-ecosystem/duq/internal/engine/claude"
	"github.com/duq-ecosystem/duq/internal/engine/native"
)

// Adapters returns the engine adapters by name.
func Adapters() map[string]adapter.Adapter {
	return map[string]adapter.Adapter{
		"antigravity": antigravity.Adapter(),
		"claude":      claude.Adapter(),
		"native":      native.Adapter(),
	}
}

// Get returns the adapter registered under name.
func Get(name string) (adapter.Adapter, error) { return adapter.Named(Adapters(), name) }

// Names returns the names of the registered adapters, sorted.
func Names() []string {
	return slices.Sorted(maps.Keys(Adapters()))
}
