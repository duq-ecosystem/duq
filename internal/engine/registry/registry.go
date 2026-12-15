// Package registry lists the engine adapters by name. An adapter is added by one line in adapters.
package registry

import (
	"fmt"
	"slices"

	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/agy"
)

var adapters = map[string]func(engine.Config) (engine.Engine, error){
	"agy": agy.New,
}

// New returns the adapter registered under name.
func New(name string, cfg engine.Config) (engine.Engine, error) {
	newAdapter, ok := adapters[name]
	if !ok {
		return nil, fmt.Errorf("no engine adapter named %q", name)
	}
	return newAdapter(cfg)
}

// Names returns the names of the registered adapters, sorted.
func Names() []string {
	names := make([]string, 0, len(adapters))
	for name := range adapters {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}
