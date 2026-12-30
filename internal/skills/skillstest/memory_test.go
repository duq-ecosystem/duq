package skillstest_test

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/skills"
	"github.com/duq-ecosystem/duq/internal/skills/skillstest"
)

// Pipeline: The store of skills keeps its contract in memory and on Postgres
func TestMemoryStoreContract(t *testing.T) {
	t.Parallel()
	skillstest.Contract(t, func(t *testing.T) skills.Store {
		t.Helper()
		return skillstest.New()
	})
}
