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
// Pipeline: Text written before a tool call is not in the reply.
// Pipeline: A step with two model calls reports the second call's usage.
// Pipeline: An answer without usage fails the step on every engine.
// Pipeline: A call of a tool that was not offered does not fail the step.
func TestTheEngineInMemoryKeepsTheContract(t *testing.T) {
	t.Parallel()
	enginetest.Contract(t, func(_ *testing.T, script enginetest.Script) engine.Engine { return enginetest.Scripted(script) })
}
