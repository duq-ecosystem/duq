// Package models reads the table of models of models.json: for each level, the model of every engine adapter. It is
// the only place that names a model.
package models

import (
	"bytes"
	"encoding/json"
	"fmt"
)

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

// Parse reads the table from the text of models.json and refuses a field other than the levels.
func Parse(data []byte) (Table, error) {
	var file struct {
		Default map[string]string `json:"default"`
		Cheap   map[string]string `json:"cheap"`
		Strong  map[string]string `json:"strong"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&file); err != nil {
		return Table{}, fmt.Errorf("models.json: %w", err)
	}
	return Table{levels: map[string]map[string]string{Default: file.Default, Cheap: file.Cheap, Strong: file.Strong}}, nil
}

// Model returns the model the table names for the level of the engine adapter.
func (t Table) Model(level, engine string) (string, error) {
	model := t.levels[level][engine]
	if model == "" {
		return "", fmt.Errorf("models.json names no model of the level %q for the engine %q", level, engine)
	}
	return model, nil
}
