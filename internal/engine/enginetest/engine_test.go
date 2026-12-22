package enginetest_test

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
)

// Pipeline: Every keeper of a sign-in passes the one sequence.
func TestTheCredentialsInMemoryKeepTheContract(t *testing.T) {
	t.Parallel()
	enginetest.CredentialsContract(t, &enginetest.Credentials{})
}

// Pipeline: Every implementation of the engine port passes the one suite.
func TestTheEngineInMemoryKeepsTheContract(t *testing.T) {
	t.Parallel()
	enginetest.Contract(t, func(_ *testing.T, script enginetest.Script) engine.Engine { return enginetest.Scripted(script) })
}
