package integration

import (
	"net"
	"strings"
	"syscall"
	"testing"

	"github.com/duq-ecosystem/duq/deploy"
)

// coreEnv is the configuration of .env.example with the variables compose.yaml gives the core, whose Postgres,
// engine port, model provider and registry are ports nothing listens on.
func coreEnv(t *testing.T) []string {
	t.Helper()
	values := map[string]string{
		"DUQ_HTTP_ADDR":        "127.0.0.1:0",
		"DUQ_POSTGRES_DSN":     "postgres://duq:duq@127.0.0.1:" + closedPort(t) + "/duq",
		"DUQ_NODES_ADDR":       "127.0.0.1:0",
		"DUQ_ENGINE_COMMAND":   "/nonexistent/runtime",
		"DUQ_ENGINE_DIR":       t.TempDir(),
		"DUQ_ENGINE_ADDR":      "127.0.0.1:" + closedPort(t),
		"DUQ_ENGINE_URL":       "http://127.0.0.1:" + closedPort(t),
		"DUQ_STORE_KEY":        storeKey,
		"DUQ_MCP_REGISTRY_URL": "http://127.0.0.1:" + closedPort(t),
		"DUQ_PUBLIC_ADDR":      "127.0.0.1:0",
	}
	var env []string
	for line := range strings.Lines(deploy.EnvExample) {
		line = strings.TrimSuffix(line, "\n")
		key, _, ok := strings.Cut(line, "=")
		if _, set := values[key]; ok && !set && !strings.HasPrefix(line, "#") {
			env = append(env, line)
		}
	}
	for key, value := range values {
		env = append(env, key+"="+value)
	}
	return env
}

func TestAHealthcheckWithNothingListeningFailsNamingThePort(t *testing.T) {
	t.Parallel()
	port := closedPort(t)
	stderr, code := run(t, binary(t), []string{"DUQ_HTTP_ADDR=127.0.0.1:" + port}, "healthcheck")
	if line := oneLine(stderr); code != 1 || !strings.HasPrefix(line, "duq: ") || !strings.Contains(line, port) {
		t.Errorf("duq healthcheck exited with %d and the standard error %q; want 1 and one line of duq: naming %s", code, stderr, port)
	}
}

func TestCoreStopsWhenTheDatabaseIsUnreachableAtStart(t *testing.T) {
	t.Parallel()
	stderr, code := run(t, binary(t), coreEnv(t))
	if line := oneLine(stderr); code != 1 || !strings.HasPrefix(line, "duq: ") || !strings.Contains(line, "DUQ_POSTGRES_DSN") {
		t.Errorf("duq exited with %d and the standard error %q; want 1 and one line of duq: naming DUQ_POSTGRES_DSN", code, stderr)
	}
}

func TestThePairingStatusOfAnUnreachableDatabaseIsTwoNamingTheAddress(t *testing.T) {
	t.Parallel()
	stderr, code := run(t, binary(t), coreEnv(t), "pair", "--status")
	if line := oneLine(stderr); code != 2 || !strings.HasPrefix(line, "duq: DUQ_POSTGRES_DSN: ") {
		t.Errorf("duq pair --status exited with %d and the standard error %q; want 2 and one line of duq: DUQ_POSTGRES_DSN", code, stderr)
	}
}

// Pipeline: An interrupted pairing status ends as an interruption.
// The database is a listener of the test that accepts the connection and answers nothing, so the program waits for
// it to open until SIGINT arrives.
func TestAnInterruptedPairingStatusEndsAsAnInterruption(t *testing.T) {
	t.Parallel()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := listener.Close(); err != nil {
			t.Error(err)
		}
	})
	env := append(coreEnv(t), "DUQ_POSTGRES_DSN=postgres://duq:duq@"+listener.Addr().String()+"/duq")
	p := start(t, binary(t), env, "pair", "--status")
	conn, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	})

	if err := p.cmd.Process.Signal(syscall.SIGINT); err != nil {
		t.Fatal(err)
	}

	if code, stderr := p.exit(), p.stderr.String(); code != 130 || stderr != "duq: interrupted\n" {
		t.Errorf("duq pair --status interrupted while the database opens exited with %d and the standard error %q; "+
			"want 130 and duq: interrupted", code, stderr)
	}
}
