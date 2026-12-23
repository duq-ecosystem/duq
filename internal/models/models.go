// Package models holds the table of models, models.json: for each level, the model of every engine adapter, and the
// context window of a model whose engine is bounded by it. It is the only place that names a model and states a fact
// of one.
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

// Window is the context window of a model, in tokens, as its provider's documentation publishes it.
type Window struct {
	// Context is the most tokens of a request and its answer together.
	Context int `json:"context"`
	// Output is the most tokens of an answer.
	Output int `json:"output"`
}

// Table is the table of models.
type Table struct {
	// Levels names the model of every engine adapter by level.
	Levels map[Level]map[string]string `json:"levels"`
	// Windows states the window of a model by its name, for a model whose engine is bounded by it.
	Windows map[string]Window `json:"windows"`
}

// Load reads the table from models.json.
func Load() (Table, error) {
	var table Table
	if err := json.Unmarshal(file, &table); err != nil {
		return Table{}, fmt.Errorf("models.json: %w", err)
	}
	return table, nil
}

// Check fails unless every level names a model for exactly the engine adapters adapters.
func (t Table) Check(adapters []string) error {
	for _, level := range []Level{Default, Cheap, Strong} {
		for _, adapter := range adapters {
			if t.Levels[level][adapter] == "" {
				return fmt.Errorf("models.json: the level %q names no model for the engine adapter %q", level, adapter)
			}
		}
		for _, named := range slices.Sorted(maps.Keys(t.Levels[level])) {
			if !slices.Contains(adapters, named) {
				return fmt.Errorf("models.json: the level %q names the engine adapter %q, which is not registered", level, named)
			}
		}
	}
	return nil
}
