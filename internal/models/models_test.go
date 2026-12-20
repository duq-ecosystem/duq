package models_test

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine/registry"
	"github.com/duq-ecosystem/duq/internal/models"
)

func TestTableNamesAModelOfEveryLevelForEveryAdapter(t *testing.T) {
	t.Parallel()
	table, err := models.Load()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("models.json")
	if err != nil {
		t.Fatal(err)
	}
	var raw map[models.Level]map[string]string
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	levels := []models.Level{models.Cheap, models.Default, models.Strong}
	if got := slices.Sorted(maps.Keys(raw)); !slices.Equal(got, levels) {
		t.Errorf("the table has the levels %q, want %q", got, levels)
	}
	names := registry.Names()
	for _, level := range levels {
		if got := slices.Sorted(maps.Keys(raw[level])); !slices.Equal(got, names) {
			t.Errorf("the level %s names the adapters %q, want %q", level, got, names)
		}
		for _, name := range names {
			if model, err := table.Model(level, name); err != nil || model == "" {
				t.Errorf("the level %s names the model %q for %s: %v", level, model, name, err)
			}
		}
	}
}
