// Package models holds the table of models, models.json: for each level, the model of every engine adapter. It is
// the only place that names a model.
package models

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
)

//go:embed models.json
var file []byte

// Level is a level of the table.
type Level string

// The levels of the table.
const (
	Default Level = "default"
	Cheap   Level = "cheap"
	Strong  Level = "strong"
)

// Table names the model of every engine adapter by level.
type Table map[Level]map[string]string

// Load reads the table from models.json.
func Load() (Table, error) {
	var table Table
	if err := json.Unmarshal(file, &table); err != nil {
		return nil, fmt.Errorf("models.json: %w", err)
	}
	return table, nil
}

// Check fails unless every level names a model for exactly the engine adapters adapters.
func (t Table) Check(adapters []string) error {
	for _, level := range []Level{Default, Cheap, Strong} {
		for _, adapter := range adapters {
			if t[level][adapter] == "" {
				return fmt.Errorf("models.json: the level %q names no model for the engine adapter %q", level, adapter)
			}
		}
		for _, named := range slices.Sorted(maps.Keys(t[level])) {
			if !slices.Contains(adapters, named) {
				return fmt.Errorf("models.json: the level %q names the engine adapter %q, which is not registered", level, named)
			}
		}
	}
	return nil
}
