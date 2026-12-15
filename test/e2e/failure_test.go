package e2e

import "testing"

func TestAnswerArrivesAfterACoreRestart(t *testing.T) {
	w := running(t)
	thoughts := w.watchThoughts()
	release := w.hold("a")
	w.send("!hold a")
	w.awaitThought(thoughts, "thinking: !hold a")
	w.core.stop()
	release()
	w.startCore()
	w.expect("echo: !hold a")
	w.send("sentinel")
	w.expect("echo: sentinel")
}

func TestNodeRestartFailsTheRunningTurn(t *testing.T) {
	w := running(t)
	thoughts := w.watchThoughts()
	w.hold("a")
	w.send("!hold a")
	w.awaitThought(thoughts, "thinking: !hold a")
	w.node.stop()
	w.startNode()
	w.send("second")
	w.expect("Turn failed: the node restarted.", "echo: second")
}

func TestEngineFailureIsReported(t *testing.T) {
	w := running(t)
	w.send("!fail")
	w.send("second")
	w.expectFailure()
	w.expect("echo: second")
}

func TestRuntimeExitIsReported(t *testing.T) {
	w := running(t)
	w.send("!exit")
	w.send("second")
	w.expectFailure()
	w.expect("echo: second")
}

func TestToolPermissionIsRejected(t *testing.T) {
	w := running(t)
	w.send("!act")
	w.send("second")
	w.expect("Turn failed: the model tried to use a tool; tools are not available yet.", "echo: second")
	w.node.waitFor("tool refused")
}
