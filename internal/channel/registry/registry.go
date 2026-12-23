// Package registry lists the channel adapters by name. An adapter is added by one line in adapters.
package registry

import (
	"net/http"

	"github.com/duq-ecosystem/duq/internal/channel/adapter"
	"github.com/duq-ecosystem/duq/internal/channel/telegram"
	"github.com/duq-ecosystem/duq/internal/channel/voice"
)

// Adapters returns the channel adapters by name, their calls to the platforms through transport.
func Adapters(transport http.RoundTripper) map[string]adapter.Adapter {
	return map[string]adapter.Adapter{
		telegram.Name: telegram.Adapter(transport),
		voice.Name:    voice.Adapter(),
	}
}

// Get returns the adapter registered under name, its calls to the platform through transport.
func Get(name string, transport http.RoundTripper) (adapter.Adapter, error) {
	return adapter.Named(Adapters(transport), name)
}
