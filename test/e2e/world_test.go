package e2e

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"google.golang.org/protobuf/proto"

	"github.com/duq-ecosystem/duq/internal/bus"
	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/test/doubles/telegram"
	"github.com/duq-ecosystem/duq/test/doubles/tools"
)

// ownerID is the Telegram user the cores of the tests serve; the owner's private chat has the same identifier.
const ownerID = 4242

// engineNode is the name of the node the cores of the tests run turns on.
const engineNode = "alpha"

// lastDatabase numbers the databases the tests create.
var lastDatabase atomic.Int64

// newDatabase creates an empty database in the shared Postgres and returns its address.
func newDatabase(t *testing.T) string {
	t.Helper()
	conn, err := pgx.Connect(t.Context(), pgDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := conn.Close(t.Context()); err != nil {
			t.Error(err)
		}
	}()
	name := "test" + strconv.FormatInt(lastDatabase.Add(1), 10)
	if _, err := conn.Exec(t.Context(), "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	dsn, err := url.Parse(pgDSN)
	if err != nil {
		t.Fatal(err)
	}
	dsn.Path = "/" + name
	return dsn.String()
}

// resetTurnStream deletes the turn stream of the shared bus, so that no event of an earlier test reaches this one.
func resetTurnStream(t *testing.T) {
	t.Helper()
	js, err := jetstream.New(connectBus(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := js.DeleteStream(t.Context(), bus.TurnStream); err != nil && !errors.Is(err, jetstream.ErrStreamNotFound) {
		t.Fatal(err)
	}
}

// newCoreEnv returns a valid core configuration with a database and a turn stream of its own, and the Telegram double
// it talks to.
func newCoreEnv(t *testing.T) ([]string, *telegram.Double) {
	t.Helper()
	resetTurnStream(t)
	tg := telegram.Start(t, "127.0.0.1:0")
	return []string{
		"DUQ_HTTP_ADDR=127.0.0.1:0",
		"DUQ_POSTGRES_DSN=" + newDatabase(t),
		"DUQ_NATS_URL=" + natsURL,
		"DUQ_TELEGRAM_BOT_TOKEN=1:test-token-test-token-test-token-te",
		"DUQ_TELEGRAM_API_URL=" + tg.URL(),
		"DUQ_TELEGRAM_OWNER_ID=" + strconv.Itoa(ownerID),
		"DUQ_TELEGRAM_POLL_TIMEOUT=50",
		"DUQ_ENGINE_NODE=" + engineNode,
	}, tg
}

// coreEnv is a valid core configuration; see newCoreEnv.
func coreEnv(t *testing.T) []string {
	t.Helper()
	env, _ := newCoreEnv(t)
	return env
}

// stop sends SIGTERM to a running program and checks that it exits with code 0.
func (p *proc) stop() {
	p.t.Helper()
	if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		p.t.Fatal(err)
	}
	if _, code := p.exit(); code != 0 {
		p.t.Fatalf("exit code %d after SIGTERM, want 0; stderr: %s", code, p.stderr)
	}
}

// world is a core and a node with the engine double, talking to a Telegram double.
type world struct {
	t       *testing.T
	tg      *telegram.Double
	coreEnv []string
	nodeEnv []string
	core    *proc
	node    *proc
}

func newWorld(t *testing.T) *world {
	t.Helper()
	env, tg := newCoreEnv(t)
	return &world{t: t, tg: tg, coreEnv: env, nodeEnv: nodeEnv(t, engineNode)}
}

// running returns a world with a running core and a running node.
func running(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.startCore()
	w.startNode()
	return w
}

func (w *world) startCore() {
	w.t.Helper()
	w.core, _ = startCore(w.t, w.coreEnv)
}

func (w *world) startNode() {
	w.t.Helper()
	w.node = start(w.t, binary(w.t, "duq-node"), w.nodeEnv)
	w.node.waitFor("ready")
}

// state is the directory of the engine double's sessions and FIFOs.
func (w *world) state() string {
	w.t.Helper()
	return envValue(w.t, w.nodeEnv, "FAKE_AGY_STATE")
}

// send gives the Telegram double a text message of the owner in the owner's private chat.
func (w *world) send(text string) {
	w.tg.Add(telegram.Text(ownerID, ownerID, "private", text))
}

// next returns the next message the core sent; it must go to the owner's chat as plain text.
func (w *world) next() string {
	w.t.Helper()
	msg := <-w.tg.Sent()
	if msg.ChatID != ownerID || msg.ParseMode != "" {
		w.t.Errorf("message %+v is not plain text to the owner's chat %d", msg, ownerID)
	}
	return msg.Text
}

// expect checks that the next messages the core sends are texts, in this order.
func (w *world) expect(texts ...string) {
	w.t.Helper()
	for _, want := range texts {
		if got := w.next(); got != want {
			w.t.Fatalf("sent %q, want %q", got, want)
		}
	}
}

// watchThoughts subscribes to the progress of all turns before anything is sent; awaitThought then waits for a
// thought.
func (w *world) watchThoughts() chan *nats.Msg {
	w.t.Helper()
	deltas := make(chan *nats.Msg, 1000)
	nc := connectBus(w.t)
	if _, err := nc.ChanSubscribe("duq.turn.*.delta", deltas); err != nil {
		w.t.Fatal(err)
	}
	if err := nc.Flush(); err != nil {
		w.t.Fatal(err)
	}
	return deltas
}

// awaitThought reads deltas until the thought text arrives, which the engine double streams when it has received
// a prompt.
func (w *world) awaitThought(deltas chan *nats.Msg, text string) {
	w.t.Helper()
	for msg := range deltas {
		var delta nodev1.TurnDelta
		if err := proto.Unmarshal(msg.Data, &delta); err != nil {
			w.t.Fatal(err)
		}
		if delta.GetKind() == nodev1.TurnDelta_KIND_THOUGHT && delta.GetText() == text {
			return
		}
	}
}

// hold creates the FIFO the prompt "!hold <name>" waits for, and returns the function that releases it.
func (w *world) hold(name string) func() {
	w.t.Helper()
	fifo := filepath.Join(w.state(), name)
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		w.t.Fatal(err)
	}
	return func() {
		w.t.Helper()
		f, err := os.OpenFile(fifo, os.O_WRONLY, 0)
		if err != nil {
			w.t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			w.t.Fatal(err)
		}
	}
}

// prompts returns every prompt the engine double has stored, over all sessions.
func (w *world) prompts() []string {
	w.t.Helper()
	files, err := filepath.Glob(filepath.Join(w.state(), "*.json"))
	if err != nil {
		w.t.Fatal(err)
	}
	var all []string
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			w.t.Fatal(err)
		}
		var prompts []string
		if err := json.Unmarshal(data, &prompts); err != nil {
			w.t.Fatal(err)
		}
		all = append(all, prompts...)
	}
	return all
}

// forgetSessions deletes the sessions the engine double has stored.
func (w *world) forgetSessions() {
	w.t.Helper()
	files, err := filepath.Glob(filepath.Join(w.state(), "*.json"))
	if err != nil {
		w.t.Fatal(err)
	}
	for _, file := range files {
		if err := os.Remove(file); err != nil {
			w.t.Fatal(err)
		}
	}
}

// expectFailure checks that the next message the core sends starts with "Turn failed: ".
func (w *world) expectFailure() {
	w.t.Helper()
	if got := w.next(); !strings.HasPrefix(got, "Turn failed: ") {
		w.t.Fatalf("sent %q, want a text that starts with %q", got, "Turn failed: ")
	}
}

// writeDomain writes the domain directory name into dir: domain.json with domainJSON and, when instructions is not
// empty, agent.md.
func writeDomain(t *testing.T, dir, name, domainJSON, instructions string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "domain.json"), []byte(domainJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	if instructions == "" {
		return
	}
	if err := os.WriteFile(filepath.Join(path, "agent.md"), []byte(instructions), 0o600); err != nil {
		t.Fatal(err)
	}
}

// testDomains writes the test domains into a new directory and returns it: alpha, whose tool server alpha-tools is a
// tool server double, beta, without a tool server, and remote, whose runner remote-runner is a tool server double.
// When secretEnv is not empty, alpha's tool server and remote's runner name it as their secret variable and the
// doubles require secret.
func testDomains(t *testing.T, secretEnv, secret string) string {
	t.Helper()
	dir := t.TempDir()
	server := map[string]string{"name": "alpha-tools", "url": tools.Start(t, "alpha-tools", secret)}
	if secretEnv != "" {
		server["secret_env"] = secretEnv
	}
	alpha, err := json.Marshal(map[string]any{"description": "Alpha things", "tools": []map[string]string{server}})
	if err != nil {
		t.Fatal(err)
	}
	writeDomain(t, dir, "alpha", string(alpha), "You are alpha.")
	writeDomain(t, dir, "beta", `{"description": "Beta things"}`, "You are beta.")
	runner := map[string]string{"url": tools.Start(t, "remote-runner", secret)}
	if secretEnv != "" {
		runner["secret_env"] = secretEnv
	}
	remote, err := json.Marshal(map[string]any{"description": "Remote things", "runner": runner})
	if err != nil {
		t.Fatal(err)
	}
	writeDomain(t, dir, "remote", string(remote), "")
	return dir
}
