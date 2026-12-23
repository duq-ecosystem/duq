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
// Pipeline: A message that comes while a tool runs is read by the next model call
// Pipeline: Two messages in one step are both read
// Pipeline: A step without a message does not wait for one
// Pipeline: A step that fails after it took a message leaves a working engine
// Pipeline: A step whose caller stops it while a message arrives leaves nothing running
func TestTheEngineInMemoryKeepsTheContract(t *testing.T) {
	t.Parallel()
	enginetest.Contract(t, func(_ *testing.T, script enginetest.Script) engine.Engine { return enginetest.Scripted(script) })
}
