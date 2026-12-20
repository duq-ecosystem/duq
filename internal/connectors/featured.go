package connectors

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

// featuredJSON is the list of the servers shipped with Duq, told first.
//
//go:embed featured.json
var featuredJSON []byte

// shippedServer is a server of the list shipped with Duq.
type shippedServer struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description"`
	URL         string `json:"url"`
	Transport   string `json:"transport"`
}

// loadFeatured returns the servers of the shipped list, in its order.
func loadFeatured() ([]shippedServer, error) {
	var list []shippedServer
	if err := json.Unmarshal(featuredJSON, &list); err != nil {
		return nil, fmt.Errorf("featured.json: %w", err)
	}
	return list, nil
}
