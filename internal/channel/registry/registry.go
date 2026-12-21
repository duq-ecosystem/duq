// Package registry lists the channel adapters by name. An adapter is added by one line in adapters.
package registry

import (
	"fmt"
	"net/http"

	"github.com/duq-ecosystem/duq/internal/channel/adapter"
	"github.com/duq-ecosystem/duq/internal/channel/telegram"
)

// Adapters returns the channel adapters by name, their calls to the platforms through transport.
func Adapters(transport http.RoundTripper) map[string]adapter.Adapter {
	return map[string]adapter.Adapter{
		telegram.Name: telegram.Adapter(transport),
	}
}

// Get returns the adapter registered under name, its calls to the platform through transport.
func Get(name string, transport http.RoundTripper) (adapter.Adapter, error) {
	a, ok := Adapters(transport)[name]
	if !ok {
		return adapter.Adapter{}, fmt.Errorf("no channel adapter named %q", name)
	}
	return a, nil
}
