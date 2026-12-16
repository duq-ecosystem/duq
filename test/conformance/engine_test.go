package conformance

import (
	"bufio"
	"context"
	"errors"
	"log/slog"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/registry"
	"github.com/duq-ecosystem/duq/internal/models"
)

// callLimit is the time limit of a call in every scenario but the one of the time limit.
const callLimit = time.Minute

// engineDouble is the double of an engine adapter's runtime and the configuration that points the adapter at it.
type engineDouble struct {
	cfg engine.Config
	// state is the directory in which the double expects the FIFO of the message "!hold <name>".
	state string
	// admit makes the double accept the sign-in and returns what the sign-in reads from its terminal.
	admit func() string
}

// engineDoubles maps an engine adapter name to the start of the double of its runtime, which is signed out.
var engineDoubles = map[string]func(t *testing.T) engineDouble{
	"antigravity": func(t *testing.T) engineDouble {
		dir := t.TempDir()
		return engineDouble{
			cfg: engine.Config{
				Model:   defaultModel(t, "antigravity"),
				Command: filepath.Join(binDir, "antigravity", "agy"),
				Dir:     dir,
				Log:     slog.New(slog.NewTextHandler(t.Output(), nil)),
			},
			state: filepath.Join(dir, "double"),
			admit: func() string { return "" },
		}
	},
	"claude": func(t *testing.T) engineDouble {
		dir := t.TempDir()
		return engineDouble{
			cfg: engine.Config{
				Model:   defaultModel(t, "claude"),
				Command: filepath.Join(binDir, "claude", "claude"),
				Dir:     dir,
				Log:     slog.New(slog.NewTextHandler(t.Output(), nil)),
			},
			state: filepath.Join(dir, "claude", "double"),
			admit: func() string { return "t-1\n" },
		}
	},
	"native": func(t *testing.T) engineDouble {
		const key = "k-1"
		state := t.TempDir()
		keys := filepath.Join(state, "keys")
		if err := os.WriteFile(keys, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		return engineDouble{
			cfg: engine.Config{
				Model: defaultModel(t, "native"),
				URL:   startChatAPI(t, keys),
				Dir:   t.TempDir(),
				Log:   slog.New(slog.NewTextHandler(t.Output(), nil)),
			},
			state: state,
			admit: func() string {
				if err := os.WriteFile(keys, []byte(key+"\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				return key + "\n"
			},
		}
	},
}

// defaultModel returns the model the table names for the level default of the engine adapter.
func defaultModel(t *testing.T, name string) string {
	t.Helper()
	table, err := models.Parse(duq.Models)
	if err != nil {
		t.Fatal(err)
	}
	model, err := table.Model(models.Default, name)
	if err != nil {
		t.Fatal(err)
	}
	return model
}

// terminal returns the read end of a pipe that holds input and then ends, as the terminal of a sign-in: a file, so
// that a runtime the sign-in runs reads it directly.
func terminal(t *testing.T, input string) *os.File {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	})
	if _, err := w.WriteString(input); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return r
}

// startChatAPI starts the double of a chat completion API that accepts the keys of the file keys, and returns its
// address. The double is killed at the end of the test.
func startChatAPI(t *testing.T, keys string) string {
	t.Helper()
	cmd := exec.Command(filepath.Join(binDir, "chatapi", "chatapi"))
	cmd.Env = append(os.Environ(), "CHATAPI_KEYS="+keys)
	cmd.Stderr = t.Output()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := cmd.Process.Kill(); err != nil {
			t.Error(err)
		}
		var exitErr *exec.ExitError
		if err := cmd.Wait(); !errors.As(err, &exitErr) {
			t.Errorf("the chat API double ended with %v, want the kill", err)
		}
	})
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatalf("the chat API double printed %q: %v", line, err)
	}
	address, ok := strings.CutPrefix(strings.TrimSuffix(line, "\n"), "listening ")
	if !ok {
		t.Fatalf("the chat API double printed %q first", line)
	}
	return address
}

// memoryCredentials keeps the secret of a sign-in in memory, for every engine of one harness.
type memoryCredentials struct {
	mu     sync.Mutex
	secret *string
}

func (c *memoryCredentials) Load(context.Context) (string, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.secret == nil {
		return "", false, nil
	}
	return *c.secret, true, nil
}

func (c *memoryCredentials) Save(_ context.Context, secret string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.secret = &secret
	return nil
}

func (c *memoryCredentials) Remove(context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.secret = nil
	return nil
}

// engineHarness is an engine adapter whose runtime is the double.
type engineHarness struct {
	// open returns a new engine of the adapter with the time limit callLimit; every engine of one harness shares the
	// runtime's directory.
	open func() engine.Engine
	// openWithin returns a new engine of the adapter with the time limit.
	openWithin func(limit time.Duration) engine.Engine
	// signIn runs the sign-in of the runtime through the adapter.
	signIn func()
	// state is the directory in which the double expects the FIFO of the message "!hold <name>".
	state string
}

// eachEngine runs scenario once per registered engine adapter, with its runtime signed in; see eachSignedOutEngine.
func eachEngine(t *testing.T, scenario func(t *testing.T, open func() engine.Engine)) {
	t.Helper()
	eachSignedOutEngine(t, func(t *testing.T, h engineHarness) {
		h.signIn()
		scenario(t, h.open)
	})
}

// eachSignedOutEngine runs scenario once per registered engine adapter, as a subtest named after the adapter, with
// its runtime signed out.
func eachSignedOutEngine(t *testing.T, scenario func(t *testing.T, h engineHarness)) {
	t.Helper()
	names := registry.Names()
	if len(names) == 0 {
		t.Fatal("no engine adapter is registered")
	}
	// A double without a registered adapter fails its subtest, so that the table and the registry cannot drift apart.
	names = slices.Compact(slices.Sorted(slices.Values(append(names, slices.Collect(maps.Keys(engineDoubles))...))))
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			start, ok := engineDoubles[name]
			if !ok {
				t.Fatalf("engine adapter %s has no double in the conformance suite", name)
			}
			double := start(t)
			double.cfg.Credentials = &memoryCredentials{}
			adapter, err := registry.Get(name)
			if err != nil {
				t.Fatal(err)
			}
			openWithin := func(limit time.Duration) engine.Engine {
				cfg := double.cfg
				cfg.Timeout = limit
				e, err := adapter.New(cfg)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := e.Close(); err != nil {
						t.Error(err)
					}
				})
				return e
			}
			scenario(t, engineHarness{
				open:       func() engine.Engine { return openWithin(callLimit) },
				openWithin: openWithin,
				signIn: func() {
					stdio := engine.Stdio{In: terminal(t, double.admit()), Out: t.Output(), Err: t.Output()}
					cfg := double.cfg
					cfg.Timeout = callLimit
					if err := adapter.Login(t.Context(), cfg, stdio); err != nil {
						t.Fatalf("sign-in: %v", err)
					}
				},
				state: double.state,
			})
		})
	}
}

// conversation turns "u:X" into a user message and "a:X" into a model message, each with the one text part X.
func conversation(t *testing.T, messages ...string) []dialog.Message {
	t.Helper()
	var out []dialog.Message
	for _, m := range messages {
		role, text, _ := strings.Cut(m, ":")
		switch role {
		case "u":
			out = append(out, dialog.Message{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: text}}})
		case "a":
			out = append(out, dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Text, Content: text}}})
		default:
			t.Fatalf("message %q is neither u: nor a:", m)
		}
	}
	return out
}

// step runs a call with the system text "be brief", the session and the messages.
func step(t *testing.T, e engine.Engine, session string, messages ...string) (engine.Reply, error) {
	t.Helper()
	return e.Step(t.Context(), engine.Request{System: "be brief", Messages: conversation(t, messages...), Session: session})
}

// reply runs a call that must succeed and checks the text of its answer.
func reply(t *testing.T, e engine.Engine, session, want string, messages ...string) engine.Reply {
	t.Helper()
	r, err := step(t, e, session, messages...)
	if err != nil {
		t.Fatalf("call %q: %v", messages, err)
	}
	if got := r.Message.Text(); got != want {
		t.Errorf("call %q answered %q, want %q", messages, got, want)
	}
	return r
}

func TestEngineAnswersFromAContext(t *testing.T) {
	eachEngine(t, func(t *testing.T, open func() engine.Engine) {
		r := reply(t, open(), "", "echo: hello", "u:hello")
		want := dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{
			{Type: dialog.Reasoning, Content: "thinking: hello"},
			{Type: dialog.Text, Content: "echo: hello"},
		}}
		if !reflect.DeepEqual(r.Message, want) {
			t.Errorf("message %+v, want %+v", r.Message, want)
		}
		if r.Usage != (dialog.Usage{InputTokens: 100, OutputTokens: 10}) {
			t.Errorf("usage %+v, want 100 input and 10 output tokens", r.Usage)
		}
	})
}

func TestEngineContinuesItsSession(t *testing.T) {
	eachEngine(t, func(t *testing.T, open func() engine.Engine) {
		e := open()
		s := reply(t, e, "", "echo: one", "u:one").Session
		if got := reply(t, e, s, "echo: one", "u:one", "a:echo: one", "u:!history").Session; got != s {
			t.Errorf("session %q, want %q", got, s)
		}
	})
}

func TestEngineBuildsASessionFromAContext(t *testing.T) {
	eachEngine(t, func(t *testing.T, open func() engine.Engine) {
		reply(t, open(), "", "echo: one|two", "u:one", "a:echo: one", "u:two", "a:echo: two", "u:!history")
	})
}

func TestEngineRebuildsALostSession(t *testing.T) {
	eachEngine(t, func(t *testing.T, open func() engine.Engine) {
		const unknown = "00000000-0000-0000-0000-000000000000"
		if got := reply(t, open(), unknown, "echo: one", "u:one", "a:echo: one", "u:!history").Session; got == unknown {
			t.Errorf("session %q, want another one", got)
		}
	})
}

func TestEngineResumesASessionInANewProcess(t *testing.T) {
	eachEngine(t, func(t *testing.T, open func() engine.Engine) {
		first := open()
		s := reply(t, first, "", "echo: one", "u:one").Session
		if err := first.Close(); err != nil {
			t.Fatal(err)
		}
		if got := reply(t, open(), s, "echo: one", "u:one", "a:echo: one", "u:!history").Session; got != s {
			t.Errorf("session %q, want %q", got, s)
		}
	})
}

func TestEngineGivesTheRuntimeTheSystemText(t *testing.T) {
	eachEngine(t, func(t *testing.T, open func() engine.Engine) {
		reply(t, open(), "", "echo: be brief", "u:!system")
	})
}

func TestEngineGivesTheRuntimeNoTools(t *testing.T) {
	eachEngine(t, func(t *testing.T, open func() engine.Engine) {
		reply(t, open(), "", "echo: none", "u:!tools")
	})
}

func TestEngineRejectsAPermissionRequest(t *testing.T) {
	eachEngine(t, func(t *testing.T, open func() engine.Engine) {
		e := open()
		const want = "the model tried to use a tool; tools are not available yet."
		if _, err := step(t, e, "", "u:!act"); err == nil || err.Error() != want {
			t.Fatalf("error %v, want %q", err, want)
		}
		reply(t, e, "", "echo: hello", "u:hello")
	})
}

// failure runs a call that must fail with the error text want.
func failure(t *testing.T, e engine.Engine, want string, messages ...string) {
	t.Helper()
	if r, err := step(t, e, "", messages...); err == nil || err.Error() != want {
		t.Fatalf("call %q returned %+v and the error %v, want %q", messages, r, err, want)
	}
}

func TestEngineEndsACallAtTheTimeLimit(t *testing.T) {
	eachSignedOutEngine(t, func(t *testing.T, h engineHarness) {
		h.signIn()
		if err := os.MkdirAll(h.state, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := syscall.Mkfifo(filepath.Join(h.state, "gate"), 0o600); err != nil {
			t.Fatal(err)
		}
		e := h.openWithin(time.Second)
		failure(t, e, "the model did not answer in time.", "u:!hold gate")
		reply(t, e, "", "echo: hello", "u:hello")
	})
}

func TestEngineReportsAnAnswerThatWasCutOff(t *testing.T) {
	eachEngine(t, func(t *testing.T, open func() engine.Engine) {
		failure(t, open(), "the model's answer was cut off at its length limit.", "u:!cut")
	})
}

func TestEngineReportsARefusal(t *testing.T) {
	eachEngine(t, func(t *testing.T, open func() engine.Engine) {
		failure(t, open(), "the model refused to answer.", "u:!refuse")
	})
}

func TestEngineReportsAnAnswerWithoutText(t *testing.T) {
	eachEngine(t, func(t *testing.T, open func() engine.Engine) {
		failure(t, open(), "the engine returned no text.", "u:!silent")
	})
}

func TestEngineTakesUserMessagesInARow(t *testing.T) {
	eachEngine(t, func(t *testing.T, open func() engine.Engine) {
		reply(t, open(), "", "echo: one", "u:one", "u:!history")
	})
}

func TestEngineReportsARuntimeFailure(t *testing.T) {
	eachEngine(t, func(t *testing.T, open func() engine.Engine) {
		e := open()
		if r, err := step(t, e, "", "u:!fail"); err == nil {
			t.Fatalf("call returned %+v and no error", r)
		}
		reply(t, e, "", "echo: hello", "u:hello")
	})
}

func TestEngineReportsARuntimeThatExits(t *testing.T) {
	eachEngine(t, func(t *testing.T, open func() engine.Engine) {
		e := open()
		if r, err := step(t, e, "", "u:!exit"); err == nil {
			t.Fatalf("call returned %+v and no error", r)
		}
		reply(t, e, "", "echo: hello", "u:hello")
	})
}

func TestSignedoutEngineRefusesTheStep(t *testing.T) {
	eachSignedOutEngine(t, func(t *testing.T, h engineHarness) {
		if r, err := step(t, h.open(), "", "u:hello"); !errors.Is(err, engine.ErrSignedOut) {
			t.Fatalf("call returned %+v and the error %v, want %v", r, err, engine.ErrSignedOut)
		}
	})
}

func TestEngineSignedInBetweenStepsAnswers(t *testing.T) {
	eachSignedOutEngine(t, func(t *testing.T, h engineHarness) {
		e := h.open()
		if _, err := step(t, e, "", "u:hello"); !errors.Is(err, engine.ErrSignedOut) {
			t.Fatalf("call returned the error %v, want %v", err, engine.ErrSignedOut)
		}
		h.signIn()
		reply(t, e, "", "echo: ping", "u:ping")
	})
}

func TestEngineWithoutASummaryGivesNone(t *testing.T) {
	eachEngine(t, func(t *testing.T, open func() engine.Engine) {
		reply(t, open(), "", "echo: none", "u:!summary")
	})
}

func TestEngineReportsTheUsageOfTheRuntime(t *testing.T) {
	eachEngine(t, func(t *testing.T, open func() engine.Engine) {
		r := reply(t, open(), "", "echo: !usage 2000", "u:!usage 2000")
		if r.Usage != (dialog.Usage{InputTokens: 2000, OutputTokens: 10}) {
			t.Errorf("usage %+v, want 2000 input and 10 output tokens", r.Usage)
		}
	})
}

// summarised runs a call with the system text "be brief", the summary, no session and the messages, and checks the
// text of its answer.
func summarised(t *testing.T, e engine.Engine, summary, want string, messages ...string) {
	t.Helper()
	r, err := e.Step(t.Context(), engine.Request{System: "be brief", Summary: summary, Messages: conversation(t, messages...)})
	if err != nil {
		t.Fatalf("call %q: %v", messages, err)
	}
	if got := r.Message.Text(); got != want {
		t.Errorf("call %q answered %q, want %q", messages, got, want)
	}
}

func TestEngineGivesTheRuntimeTheSummary(t *testing.T) {
	eachEngine(t, func(t *testing.T, open func() engine.Engine) {
		summarised(t, open(), "earlier: tea", "echo: earlier: tea", "u:!summary")
	})
}

func TestEngineGivesTheRuntimeTheSummaryBeforeTheMessages(t *testing.T) {
	eachEngine(t, func(t *testing.T, open func() engine.Engine) {
		summarised(t, open(), "earlier: tea", "echo: one", "u:one", "a:echo: one", "u:!history")
	})
}
