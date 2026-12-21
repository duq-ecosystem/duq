package manager

import (
	_ "embed"
	"encoding/json"
	"fmt"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// featuredJSON is the list of the servers shipped with Duq, told first.
//
//go:embed featured.json
var featuredJSON []byte

// featured is a server of the list shipped with Duq.
type featured struct {
	connectors.Connector
	Description string `json:"description"`
}

// loadFeatured returns the servers of the shipped list, in its order.
func loadFeatured() ([]featured, error) {
	var list []featured
	if err := json.Unmarshal(featuredJSON, &list); err != nil {
		return nil, fmt.Errorf("featured.json: %w", err)
	}
	return list, nil
}
