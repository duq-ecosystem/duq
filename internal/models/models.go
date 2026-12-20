// Package models holds the table of models, models.json: for each level, the model of every engine adapter. It is
// the only place that names a model.
package models

import (
	_ "embed"
	"encoding/json"
	"fmt"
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
type Table struct {
	levels map[Level]map[string]string
}

// Load reads the table from models.json.
func Load() (Table, error) {
	var table Table
	if err := json.Unmarshal(file, &table.levels); err != nil {
		return Table{}, fmt.Errorf("models.json: %w", err)
	}
	return table, nil
}

// Model returns the model the table names for the level of the engine adapter.
func (t Table) Model(level Level, engine string) (string, error) {
	model := t.levels[level][engine]
	if model == "" {
		return "", fmt.Errorf("models.json names no model of the level %q for the engine %q", level, engine)
	}
	return model, nil
}
