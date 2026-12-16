// Package models holds the table of models, models.json: for each level, the model of every engine adapter. It is
// the only place that names a model.
package models

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed models.json
var file []byte

// The levels of the table.
const (
	Default = "default"
	Cheap   = "cheap"
	Strong  = "strong"
)

// Table names the model of every engine adapter by level.
type Table struct {
	levels map[string]map[string]string
}

// Load reads the table from models.json and refuses a field other than the levels.
func Load() (Table, error) {
	var levels struct {
		Default map[string]string `json:"default"`
		Cheap   map[string]string `json:"cheap"`
		Strong  map[string]string `json:"strong"`
	}
	decoder := json.NewDecoder(bytes.NewReader(file))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&levels); err != nil {
		return Table{}, fmt.Errorf("models.json: %w", err)
	}
	return Table{levels: map[string]map[string]string{Default: levels.Default, Cheap: levels.Cheap, Strong: levels.Strong}}, nil
}

// Model returns the model the table names for the level of the engine adapter.
func (t Table) Model(level, engine string) (string, error) {
	model := t.levels[level][engine]
	if model == "" {
		return "", fmt.Errorf("models.json names no model of the level %q for the engine %q", level, engine)
	}
	return model, nil
}
