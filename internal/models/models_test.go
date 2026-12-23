package models

import (
	"testing"
)

// Pipeline: A table that misses an adapter stops the core.
// Pipeline: A table that lacks a model of an adapter is refused.
// Pipeline: A table that names an adapter nobody registered is refused.
// Pipeline: Every registered engine adapter has models for all three levels.
func TestATableThatMissesAnAdapterStopsTheCore(t *testing.T) {
	t.Parallel()
	full := map[string]string{"first": "model-a", "second": "model-b"}
	tests := []struct {
		name   string
		levels map[Level]map[string]string
		want   string
	}{
		{
			name:   "a_level_names_no_model_for_an_adapter",
			levels: map[Level]map[string]string{Default: {"first": "model-a"}, Cheap: full, Strong: full},
			want:   `models.json: the level "default" names no model for the engine adapter "second"`,
		},
		{
			name:   "a_level_names_an_adapter_that_is_not_registered",
			levels: map[Level]map[string]string{Default: full, Cheap: {"first": "a", "second": "b", "third": "c"}, Strong: full},
			want:   `models.json: the level "cheap" names the engine adapter "third", which is not registered`,
		},
		{
			name:   "a_level_is_absent",
			levels: map[Level]map[string]string{Default: full, Cheap: full},
			want:   `models.json: the level "strong" names no model for the engine adapter "first"`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			err := Table{Levels: test.levels}.Check([]string{"first", "second"})
			if err == nil || err.Error() != test.want {
				t.Errorf("Check(first, second) = %v; want %s", err, test.want)
			}
		})
	}
}
