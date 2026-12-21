package main

import (
	_ "embed"
	"encoding/json"
	"fmt"

	"github.com/duq-ecosystem/duq/internal/connectors/manager"
)

// featuredJSON is the list of the servers shipped with Duq, told first.
//
//go:embed featured.json
var featuredJSON []byte

// featured returns the servers of the shipped list, in its order.
func featured() ([]manager.Featured, error) {
	var list []manager.Featured
	if err := json.Unmarshal(featuredJSON, &list); err != nil {
		return nil, fmt.Errorf("featured.json: %w", err)
	}
	return list, nil
}
