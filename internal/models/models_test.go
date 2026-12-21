package models_test

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine/registry"
	"github.com/duq-ecosystem/duq/internal/models"
)

func TestTheShippedTableNamesAModelOfEveryLevelForEveryRegisteredAdapter(t *testing.T) {
	t.Parallel()
	table, err := models.Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := table.Check(registry.Names()); err != nil {
		t.Fatal(err)
	}
}

func TestATableThatMissesAnAdapterStopsTheCore(t *testing.T) {
	t.Parallel()
	full := map[string]string{"first": "model-a", "second": "model-b"}
	tests := []struct {
		name  string
		table models.Table
		want  string
	}{
		{
			name:  "a level names no model for an adapter",
			table: models.Table{models.Default: {"first": "model-a"}, models.Cheap: full, models.Strong: full},
			want:  `models.json: the level "default" names no model for the engine adapter "second"`,
		},
		{
			name:  "a level names an adapter that is not registered",
			table: models.Table{models.Default: full, models.Cheap: {"first": "a", "second": "b", "third": "c"}, models.Strong: full},
			want:  `models.json: the level "cheap" names the engine adapter "third", which is not registered`,
		},
		{
			name:  "a level is absent",
			table: models.Table{models.Default: full, models.Cheap: full},
			want:  `models.json: the level "strong" names no model for the engine adapter "first"`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			err := test.table.Check([]string{"first", "second"})
			if err == nil || err.Error() != test.want {
				t.Errorf("the check gives %v, want %s", err, test.want)
			}
		})
	}
}
