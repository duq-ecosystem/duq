package connectors

// LoadFeatured gives the tests of the package connectors_test the shipped list.
var LoadFeatured = loadFeatured

// GrantName gives the tests the name of the secret of the sign-in of a connector.
func GrantName(c Connector) string {
	return grantName(c.ID)
}

// KeyName gives the tests the name of the secret of the keys of a connector.
func KeyName(c Connector) string {
	return secretName(c.ID)
}
