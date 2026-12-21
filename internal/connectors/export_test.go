package connectors

import "context"

// LoadFeatured gives the tests of the package connectors_test the shipped list.
var LoadFeatured = loadFeatured

// Resolve gives the tests of the package connectors_test the connector of the server resolved by the catalogue of the
// registry reg.
func Resolve(ctx context.Context, reg Registry, server string, taken func(name, url string) bool) (Connector, error) {
	c, err := newCatalogue(reg)
	if err != nil {
		return Connector{}, err
	}
	return c.resolve(ctx, server, taken)
}
