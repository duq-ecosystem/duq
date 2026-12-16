package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// subscriptionToken is the token the Claude CLI double accepts.
const subscriptionToken = "t-1"

// newClaudeWorld returns a world whose core runs the engine claude with the Claude CLI double, with the engine signed
// out and the core not started.
func newClaudeWorld(t *testing.T) *world {
	t.Helper()
	w := newSignedOutWorld(t)
	w.coreEnv = withEnv(w.coreEnv, "DUQ_ENGINE", ptr("claude"))
	w.coreEnv = withEnv(w.coreEnv, "DUQ_ENGINE_COMMAND", ptr(binary(t, "claude")))
	return w
}

// startClaude signs the world's engine in with the token and starts its core, which greets its owner.
func (w *world) startClaude(token string) {
	w.t.Helper()
	if stdout, code := w.login(token + "\n"); code != 0 {
		w.t.Fatalf("duq login exited with %d:\n%s", code, stdout)
	}
	w.startCore()
	w.expect(greeting)
}

// runningClaude returns a Claude world signed in with subscriptionToken whose core has greeted its owner.
func runningClaude(t *testing.T) *world {
	t.Helper()
	w := newClaudeWorld(t)
	w.startClaude(subscriptionToken)
	return w
}

func TestCoreAnswersThroughTheClaudeEngine(t *testing.T) {
	w := runningClaude(t)
	w.send("hello")
	w.expect("echo: hello")
	replied := ofType(w.events(), "model.replied")
	if len(replied) != 1 {
		t.Fatalf("the journal holds %d model.replied, want 1", len(replied))
	}
	assertJSON(t, "the message", field(t, replied[0], "message"),
		`{"role":"assistant","parts":[{"type":"reasoning","content":"thinking: hello"},{"type":"text","content":"echo: hello"}]}`)
	assertJSON(t, "the usage", field(t, replied[0], "usage"), `{"input_tokens":100,"output_tokens":10}`)
	if session, ok := field(t, replied[0], "session").(string); !ok || session == "" {
		t.Errorf("the session is %v, want a text that is not empty", field(t, replied[0], "session"))
	}
}

func TestClaudeEngineKeepsItsProcessBetweenSteps(t *testing.T) {
	w := runningClaude(t)
	answers := w.say("!process", "!process")
	if answers[0] != answers[1] || !strings.HasPrefix(answers[0], "echo: ") {
		t.Errorf("the answers are %q, want two equal answers of the double", answers)
	}
}

func TestAPIKeyOfTheEnvironmentDoesNotReachTheCLI(t *testing.T) {
	w := newClaudeWorld(t)
	w.coreEnv = append(w.coreEnv, "ANTHROPIC_API_KEY=k-1")
	w.startClaude(subscriptionToken)
	w.send("!credentials")
	w.expect("echo: CLAUDE_CODE_OAUTH_TOKEN")
}

func TestLoginKeepsTheSubscriptionToken(t *testing.T) {
	w := newClaudeWorld(t)
	if stdout, code := w.login(subscriptionToken + "\n"); code != 0 {
		t.Fatalf("duq login exited with %d:\n%s", code, stdout)
	}
	calls, err := os.ReadFile(filepath.Join(envValue(t, w.coreEnv, "DUQ_ENGINE_DIR"), "claude", "double", "setup-token"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(calls), "\n"); n != 1 {
		t.Errorf("the CLI's setup-token ran %d times, want 1", n)
	}
	if code := w.loginStatus(); code != 0 {
		t.Errorf("duq login --status exited with %d, want 0", code)
	}
	if got := w.credentials()["claude"]; got != subscriptionToken {
		t.Errorf("the table credentials holds %q for the engine claude, want %q", got, subscriptionToken)
	}
}

func TestRefusedTokenSignsTheEngineOut(t *testing.T) {
	w := newClaudeWorld(t)
	w.startClaude("t-2")
	w.send("hello")
	w.expect("Turn failed: the engine is signed out; run the install command on the server again.")
	if code := w.loginStatus(); code != 1 {
		t.Errorf("duq login --status exited with %d, want 1", code)
	}
	if secret, ok := w.credentials()["claude"]; ok {
		t.Errorf("the table credentials holds %q for the engine claude, want nothing", secret)
	}
}

func TestUsageLimitOfTheSubscriptionIsNamed(t *testing.T) {
	w := runningClaude(t)
	w.send("!limit")
	w.expect("Turn failed: the Claude subscription's usage limit is reached.")
}

func TestErrorOfTheCLIIsShownWithItsText(t *testing.T) {
	w := runningClaude(t)
	w.send("!fail")
	w.expect("Turn failed: the Claude CLI failed: the double failed the call")
}
