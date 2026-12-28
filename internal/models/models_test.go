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

func TestTableEffortAndValidation(t *testing.T) {
	t.Parallel()
	full := map[string]string{"native": "model-r"}
	tbl := Table{
		Levels: map[Level]map[string]string{Default: full, Cheap: full, Strong: full},
		Reasoning: map[string]map[Level]string{
			"model-r": {Cheap: "low", Default: "medium", Strong: "high"},
		},
	}
	if err := tbl.Check([]string{"native"}); err != nil {
		t.Fatalf("Check(valid reasoning) = %v; want nil", err)
	}
	if got := tbl.Effort("model-r", Strong); got != "high" {
		t.Fatalf("Effort(model-r, strong) = %q; want high", got)
	}
	if got := tbl.Effort("deepseek-flash", Default); got != "" {
		t.Fatalf("Effort(undeclared) = %q; want empty", got)
	}
	bad := Table{
		Levels:    tbl.Levels,
		Reasoning: map[string]map[Level]string{"model-r": {Default: "extreme"}},
	}
	if err := bad.Check([]string{"native"}); err == nil {
		t.Fatal("Check(invalid reasoning effort) = nil; want error")
	}
	badLevel := Table{
		Levels:    tbl.Levels,
		Reasoning: map[string]map[Level]string{"model-r": {"ultra": "high"}},
	}
	if err := badLevel.Check([]string{"native"}); err == nil {
		t.Fatal("Check(invalid reasoning level) = nil; want error")
	}
}
