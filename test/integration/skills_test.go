package integration

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/skills"
	skillspg "github.com/duq-ecosystem/duq/internal/skills/postgres"
	"github.com/duq-ecosystem/duq/internal/skills/skillstest"
)

// Pipeline: The store of skills keeps its contract in memory and on Postgres
func TestTheSkillsInPostgresKeepTheContract(t *testing.T) {
	t.Parallel()
	skillstest.Contract(t, func(t *testing.T) skills.Store {
		t.Helper()
		return skillspg.New(migratedPool(t))
	})
}

// Pipeline: Migration 0025 creates an empty skills table
func TestMigration0025CreatesAnEmptySkillsTable(t *testing.T) {
	t.Parallel()
	store := skillspg.New(migratedPool(t))
	got, err := store.List(t.Context())
	if err != nil {
		t.Fatalf("List() after migrations.Up = %v; want nil", err)
	}
	if len(got) != 0 {
		t.Fatalf("List() after migrations.Up = %+v; want empty", got)
	}
}
