package e2e

import "testing"

func TestCoreRestartFailsTheRunningTurn(t *testing.T) {
	w := running(t)
	held := w.hold("a")
	w.send("!hold a")
	held()
	w.core.stop()
	w.startCore()
	w.send("second")
	w.expect("Turn failed: the core restarted.", "echo: second")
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
}

func TestSignedoutEngineTellsTheOwnerHowToSignIn(t *testing.T) {
	w := newSignedOutWorld(t)
	w.startCore()
	w.expect(greeting)
	w.send("hello")
	w.expect("Turn failed: the engine is signed out; run the install command on the server again.")
}
