package e2e

import (
	"crypto/rand"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/agents"
)

func TestToolRequestWithoutTheSecretIsRefused(t *testing.T) {
	w := newWorld(t)
	w.node = start(t, binary(t, "duq-node"), w.nodeEnv)
	addr, ok := w.node.waitFor("tools listening")["addr"].(string)
	if !ok {
		t.Fatal("the tools listening line has no addr")
	}
	// A node stopped before it is ready may fail its start; the test stops it when it is ready.
	w.node.waitFor("ready")
	initialize := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18",` +
		`"capabilities":{},"clientInfo":{"name":"e2e","version":"1"}}}`
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://"+addr, strings.NewReader(initialize))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status %d, want %d", resp.StatusCode, http.StatusUnauthorized)
	}
}

func TestUnknownAgentIsRefused(t *testing.T) {
	w := running(t)
	w.send("!delegate ghost one")
	w.expect("delegate failed: unknown agent: ghost")
}

func TestTheLeadCannotBeDelegatedTo(t *testing.T) {
	w := running(t)
	w.send("!delegate duq one")
	w.expect("delegate failed: unknown agent: duq")
}

// systemLines returns the lines of the answer to "!system" that start with "- ".
func systemLines(answer string) []string {
	var lines []string
	for line := range strings.SplitSeq(answer, "\n") {
		if strings.HasPrefix(line, "- ") {
			lines = append(lines, line)
		}
	}
	return lines
}

func TestLeadGetsItsInstructionsAndTheListOfDomains(t *testing.T) {
	w := running(t)
	w.send("!system")
	got := w.next()
	instructions, list, ok := strings.Cut(strings.TrimPrefix(got, "echo: "), "\n\n- ")
	if !strings.HasPrefix(got, "echo: ") || !ok || instructions == "" || strings.Contains(instructions, "\n- ") {
		t.Fatalf("answer %q is not the instructions, an empty line, and the domain lines", got)
	}
	names := []string{"alpha", "beta", "operator", "remote", "scout", "secretary", "shopper", "steward"}
	lines := strings.Split("- "+list, "\n")
	if len(lines) != len(names) {
		t.Fatalf("domain lines %q, want one for each of %q", lines, names)
	}
	for i, n := range names {
		if !strings.HasPrefix(lines[i], "- "+n+": ") {
			t.Errorf("line %d is %q, want the line of %s", i, lines[i], n)
		}
	}
	if lines[0] != "- alpha: Alpha things" {
		t.Errorf("line of alpha is %q, want %q", lines[0], "- alpha: Alpha things")
	}
}

func TestBuiltInDomainsAreLoaded(t *testing.T) {
	w := running(t)
	w.send("!system")
	lines := systemLines(w.next())
	for _, n := range []string{"operator", "scout", "secretary", "shopper", "steward"} {
		count := 0
		for _, line := range lines {
			if strings.HasPrefix(line, "- "+n+": ") {
				count++
			}
		}
		if count != 1 {
			t.Errorf("%d lines for %s in %q, want 1", count, n, lines)
		}
	}
}

func TestDomainFromTheDirectoryBecomesASpecialist(t *testing.T) {
	w := running(t)
	w.send("!delegate alpha !system")
	w.expect("delegated: echo: You are alpha.")
}

func TestDelegatedTaskIsAnsweredByTheSpecialist(t *testing.T) {
	w := running(t)
	w.send("!delegate alpha one")
	w.expect("delegated: echo: one")
}

func TestLeadsConversationHoldsOnlyItsOwnMessages(t *testing.T) {
	w := running(t)
	w.send("one")
	w.send("!delegate alpha two")
	w.send("!history")
	w.expect("echo: one", "delegated: echo: two", "echo: one|!delegate alpha two")
}

func TestSpecialistDoesNotSeeTheConversation(t *testing.T) {
	w := running(t)
	w.send("one")
	w.send("!delegate alpha !history")
	w.expect("echo: one", "delegated: echo: ")
}

func TestSpecialistDoesNotSeeAnEarlierDelegation(t *testing.T) {
	w := running(t)
	w.send("!delegate alpha one")
	w.send("!delegate alpha !history")
	w.expect("delegated: echo: one", "delegated: echo: ")
}

func TestSpecialistCannotDelegate(t *testing.T) {
	w := running(t)
	w.send("!delegate alpha !delegate beta one")
	w.expect("delegated: echo: no tool server duq")
}

func TestSpecialistUsesAToolOfItsDomain(t *testing.T) {
	w := running(t)
	w.send("!delegate alpha !tool alpha-tools hi")
	w.expect("delegated: tool: alpha-tools: hi")
}

// runningWithSecrets returns a running world whose test domains require a secret from the node's environment.
func runningWithSecrets(t *testing.T) *world {
	t.Helper()
	const secretEnv = "DUQ_TEST_DOMAIN_SECRET" //nolint:gosec // G101: the name of a variable, not a credential.
	secret := rand.Text()
	w := newWorld(t)
	w.nodeEnv = withEnv(w.nodeEnv, "DUQ_NODE_DOMAINS_DIR", ptr(testDomains(t, secretEnv, secret)))
	w.nodeEnv = append(w.nodeEnv, secretEnv+"="+secret)
	w.startCore()
	w.startNode()
	return w
}

func TestToolServerGetsTheDomainsSecret(t *testing.T) {
	w := runningWithSecrets(t)
	w.send("!delegate alpha !tool alpha-tools hi")
	w.expect("delegated: tool: alpha-tools: hi")
}

func TestRunnerGetsTheDomainsSecret(t *testing.T) {
	w := runningWithSecrets(t)
	w.send("!delegate remote one")
	w.expect("delegated: remote-runner: one")
}

func TestSpecialistCannotUseAToolOfAnotherDomain(t *testing.T) {
	w := running(t)
	w.send("!delegate beta !tool alpha-tools hi")
	w.expect("delegated: echo: no tool server alpha-tools")
}

func TestLeadCannotUseADomainsTool(t *testing.T) {
	w := running(t)
	w.send("!tool alpha-tools hi")
	w.expect("echo: no tool server alpha-tools")
}

func TestSpecialistsFailedTurnIsReported(t *testing.T) {
	w := running(t)
	w.send("!delegate alpha !fail")
	w.send("second")
	if got := w.next(); !strings.HasPrefix(got, "delegate failed: ") {
		t.Fatalf("sent %q, want a text that starts with %q", got, "delegate failed: ")
	}
	w.expect("echo: second")
}

func TestDomainWithARunnerAnswersADelegation(t *testing.T) {
	w := running(t)
	w.send("!delegate remote one")
	w.expect("delegated: remote-runner: one")
}

func TestRunnersErrorIsReported(t *testing.T) {
	w := running(t)
	w.send("!delegate remote boom")
	w.send("second")
	w.expect("delegate failed: boom", "echo: second")
}

func TestConversationFromBeforeANodeRestartCanDelegate(t *testing.T) {
	w := running(t)
	w.send("one")
	w.expect("echo: one")
	w.node.stop()
	w.startNode()
	w.send("!delegate alpha two")
	w.send("!system")
	w.expect("delegated: echo: two")
	set, err := agents.Load(t.TempDir(), os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	instructions, _, _ := strings.Cut(set.LeadSystem(), "\n\n- ")
	if got := w.next(); !strings.HasPrefix(got, "echo: "+instructions+"\n\n") {
		t.Fatalf("sent %q, want %q followed by the lead's instructions", got, "echo: ")
	}
}
