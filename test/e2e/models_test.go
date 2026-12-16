package e2e

import (
	"testing"

	"github.com/duq-ecosystem/duq"
	"github.com/duq-ecosystem/duq/internal/models"
)

// defaultModel returns the model the table names for the level default of the engine.
func defaultModel(t *testing.T, engine string) string {
	t.Helper()
	table, err := models.Parse(duq.Models)
	if err != nil {
		t.Fatal(err)
	}
	model, err := table.Model(models.Default, engine)
	if err != nil {
		t.Fatal(err)
	}
	return model
}

func TestCoreCallsTheModelOfTheDefaultLevel(t *testing.T) {
	w := running(t)
	w.send("!model")
	w.expect("echo: " + defaultModel(t, envValue(t, w.coreEnv, "DUQ_ENGINE")))
}

func TestModelOfTheEnvironmentIsNotRead(t *testing.T) {
	w := newWorld(t)
	w.coreEnv = withEnv(w.coreEnv, "DUQ_ENGINE_MODEL", ptr("m-1"))
	w.startCore()
	w.expect(greeting)
	w.send("!model")
	w.expect("echo: " + defaultModel(t, envValue(t, w.coreEnv, "DUQ_ENGINE")))
}
