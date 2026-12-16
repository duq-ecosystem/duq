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

	"github.com/duq-ecosystem/duq/test/doubles/telegram"
)

// ownerID is the Telegram user the cores of the tests serve; the owner's private chat has the same identifier.
const ownerID = 4242

// inboxStream is the stream of the inbox, which every test starts without.
const inboxStream = "DUQ_INBOX"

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

// resetInbox deletes the inbox stream of the shared bus, so that no input of an earlier test reaches this one.
func resetInbox(t *testing.T) {
	t.Helper()
	js, err := jetstream.New(connectBus(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := js.DeleteStream(t.Context(), inboxStream); err != nil && !errors.Is(err, jetstream.ErrStreamNotFound) {
		t.Fatal(err)
	}
}

// newCoreEnv returns a valid core configuration with a database, an inbox and an engine directory of its own, the
// engine double as its runtime, and the Telegram double it talks to.
func newCoreEnv(t *testing.T) ([]string, *telegram.Double) {
	t.Helper()
	resetInbox(t)
	tg := telegram.Start(t, "127.0.0.1:0")
	return []string{
		"DUQ_HTTP_ADDR=127.0.0.1:0",
		"DUQ_POSTGRES_DSN=" + newDatabase(t),
		"DUQ_NATS_URL=" + natsURL,
		"DUQ_TELEGRAM_BOT_TOKEN=1:test-token-test-token-test-token-te",
		"DUQ_TELEGRAM_API_URL=" + tg.URL(),
		"DUQ_TELEGRAM_OWNER_ID=" + strconv.Itoa(ownerID),
		"DUQ_TELEGRAM_POLL_TIMEOUT=50",
		"DUQ_ENGINE=antigravity",
		"DUQ_ENGINE_MODEL=gemini-4-neon-high",
		"DUQ_ENGINE_COMMAND=" + binary(t, "antigravity"),
		"DUQ_ENGINE_DIR=" + t.TempDir(),
		"DUQ_ENGINE_TIMEOUT=600",
		"DUQ_CONTEXT_LIMIT=150000",
		"DUQ_CONTEXT_KEEP_TURNS=10",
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

// world is a core with the engine double, talking to a Telegram double.
type world struct {
	t       *testing.T
	tg      *telegram.Double
	coreEnv []string
	core    *proc
	// inboxCreated receives the advisory of the creation of the inbox stream, which the first core creates.
	inboxCreated chan *nats.Msg
}

// newWorld returns a world whose engine runtime is signed in and whose core is not started.
func newWorld(t *testing.T) *world {
	t.Helper()
	w := newSignedOutWorld(t)
	w.signIn()
	return w
}

// newSignedOutWorld returns a world whose engine runtime is signed out and whose core is not started.
func newSignedOutWorld(t *testing.T) *world {
	t.Helper()
	env, tg := newCoreEnv(t)
	created := make(chan *nats.Msg, 1)
	nc := connectBus(t)
	if _, err := nc.ChanSubscribe("$JS.EVENT.ADVISORY.STREAM.CREATED."+inboxStream, created); err != nil {
		t.Fatal(err)
	}
	if err := nc.Flush(); err != nil {
		t.Fatal(err)
	}
	return &world{t: t, tg: tg, coreEnv: env, inboxCreated: created}
}

// signIn runs the sign-in of the engine double with the world's engine directory as its home.
func (w *world) signIn() {
	w.t.Helper()
	env := []string{"HOME=" + envValue(w.t, w.coreEnv, "DUQ_ENGINE_DIR")}
	if _, stderr, code := run(w.t, binary(w.t, "antigravity"), env, "login", "--no-browser"); code != 0 {
		w.t.Fatalf("sign-in of the engine double: exit code %d; stderr: %s", code, stderr)
	}
}

// running returns a world with a running core that has greeted its owner.
func running(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.startCore()
	w.expect(greeting)
	return w
}

// startCore starts the core; the first start of the world returns once the core has created the inbox stream.
func (w *world) startCore() {
	w.t.Helper()
	w.core, _ = startCore(w.t, w.coreEnv)
	if w.inboxCreated != nil {
		<-w.inboxCreated
		w.inboxCreated = nil
	}
}

// state is the directory of the engine double's sessions and FIFOs.
func (w *world) state() string {
	w.t.Helper()
	return filepath.Join(envValue(w.t, w.coreEnv, "DUQ_ENGINE_DIR"), "double")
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

// expectFailure checks that the next message the core sends starts with "Turn failed: ".
func (w *world) expectFailure() {
	w.t.Helper()
	if got := w.next(); !strings.HasPrefix(got, "Turn failed: ") {
		w.t.Fatalf("sent %q, want a text that starts with %q", got, "Turn failed: ")
	}
}

// hold creates the FIFO the message "!hold <name>" waits for. The returned function returns once the engine double
// holds the message, and returns in turn the function that releases it.
func (w *world) hold(name string) (held func() (release func())) {
	w.t.Helper()
	if err := os.MkdirAll(w.state(), 0o700); err != nil {
		w.t.Fatal(err)
	}
	fifo := filepath.Join(w.state(), name)
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		w.t.Fatal(err)
	}
	return func() func() {
		w.t.Helper()
		// Opening a FIFO for writing returns once the double has opened it for reading.
		f, err := os.OpenFile(fifo, os.O_WRONLY, 0)
		if err != nil {
			w.t.Fatal(err)
		}
		closed := false
		release := func() {
			w.t.Helper()
			if closed {
				return
			}
			closed = true
			if err := f.Close(); err != nil {
				w.t.Fatal(err)
			}
		}
		w.t.Cleanup(release)
		return release
	}
}

// prompts returns every user message the engine double has recorded, over all sessions.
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
		var session struct {
			Messages []string `json:"messages"`
		}
		if err := json.Unmarshal(data, &session); err != nil {
			w.t.Fatal(err)
		}
		all = append(all, session.Messages...)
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
	if len(files) == 0 {
		w.t.Fatal("the engine double has stored no session")
	}
	for _, file := range files {
		if err := os.Remove(file); err != nil {
			w.t.Fatal(err)
		}
	}
}
