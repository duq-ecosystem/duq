package install

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine/registry"
)

func TestAnEngineWithoutARuntimeHasNoRuntimeToInstall(t *testing.T) {
	t.Parallel()
	for _, name := range registry.Names() {
		adapter, err := registry.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if adapter.Runtime {
			continue
		}
		c := newConfig(nil, map[string]string{keyEngine: name})
		path, err := c.runtime(t.Context())
		if err != nil || path != noRuntime {
			t.Errorf("the runtime of the engine %s is %q, %v, want %q", name, path, err, noRuntime)
		}
	}
}
