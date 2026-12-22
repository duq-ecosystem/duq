package enginetest_test

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
)

func TestTheCredentialsInMemoryKeepTheContract(t *testing.T) {
	t.Parallel()
	enginetest.CredentialsContract(t, func(*testing.T) adapter.Credentials { return &enginetest.Credentials{} })
}

// Pipeline: Every implementation of the engine port passes the one suite.
func TestTheEngineInMemoryKeepsTheContract(t *testing.T) {
	t.Parallel()
	enginetest.Contract(t, func(_ *testing.T, script enginetest.Script) engine.Engine { return enginetest.Scripted(script) })
}
