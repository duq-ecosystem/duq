package manager

import (
	"context"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// LoadFeatured gives the tests of the package connectors_test the shipped list.
var LoadFeatured = loadFeatured

// Resolve gives the tests of the package connectors_test the connector of the server resolved by the catalogue of the
// registry reg.
func Resolve(ctx context.Context, reg connectors.Registry, server string, taken func(name, url string) bool) (connectors.Connector, error) {
	c, err := newCatalogue(reg)
	if err != nil {
		return connectors.Connector{}, err
	}
	return c.resolve(ctx, server, taken)
}
