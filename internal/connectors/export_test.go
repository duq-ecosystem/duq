package connectors

// LoadFeatured gives the tests of the package connectors_test the shipped list.
var LoadFeatured = loadFeatured

// Renewals returns the number of connectors whose renewal mutex m keeps.
func Renewals(m *Manager) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.renewing)
}
