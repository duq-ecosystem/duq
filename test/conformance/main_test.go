// Package conformance is the engine conformance suite (A-13): every scenario runs once per registered adapter,
// each adapter against the double of its runtime (A-14). No test names an adapter.
package conformance

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/registry"
	"github.com/duq-ecosystem/duq/test/doubles/tools"
)

// binDir holds the executables of the runtime doubles, each alone in its own directory.
var binDir string

func TestMain(m *testing.M) {
	code, err := setUp(m)
	if err != nil {
		fmt.Fprintln(os.Stderr, "conformance:", err)
		os.Exit(1)
	}
	os.Exit(code)
}

func setUp(m *testing.M) (int, error) {
	dir, err := os.MkdirTemp("", "duq-conformance-")
	if err != nil {
		return 0, err
	}
	binDir = dir
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			fmt.Fprintln(os.Stderr, "conformance: remove build directory:", err)
		}
	}()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		return 0, err
	}
	cmd := exec.Command("go", "build", "-o", filepath.Join(binDir, "agy", "agy"), "./test/doubles/agy")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		return 0, fmt.Errorf("build the agy double: %w\n%s", err, out)
	}
	return m.Run(), nil
}

// double is a runtime double prepared for one test.
type double struct {
	config engine.Config
	// hold creates what the prompt "!hold <name>" waits for and returns the function that releases it.
	hold func(t *testing.T, name string) (release func())
}

// doubles maps an adapter name to the preparation of the double of its runtime. The preparation leaves only the
// double reachable: PATH holds nothing else.
var doubles = map[string]func(t *testing.T) double{
	"agy": func(t *testing.T) double {
		state := t.TempDir()
		t.Setenv("PATH", filepath.Join(binDir, "agy"))
		t.Setenv("HOME", t.TempDir())
		t.Setenv("FAKE_AGY_STATE", state)
		return double{
			config: engine.Config{Model: "gemini-4-neon-high", Dir: t.TempDir(), Log: slog.New(slog.NewTextHandler(t.Output(), nil))},
			hold: func(t *testing.T, name string) func() {
				t.Helper()
				fifo := filepath.Join(state, name)
				if err := syscall.Mkfifo(fifo, 0o600); err != nil {
					t.Fatal(err)
				}
				return func() {
					f, err := os.OpenFile(fifo, os.O_WRONLY, 0)
					if err != nil {
						t.Error(err)
						return
					}
					if err := f.Close(); err != nil {
						t.Error(err)
					}
				}
			},
		}
	},
}

// eachAdapter runs scenario once per registered adapter, as a subtest named after the adapter.
func eachAdapter(t *testing.T, scenario func(t *testing.T, d double, open func() engine.Engine)) {
	t.Helper()
	names := registry.Names()
	if len(names) == 0 {
		t.Fatal("no engine adapter is registered")
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			prepare, ok := doubles[name]
			if !ok {
				t.Fatalf("adapter %s has no double in the conformance suite", name)
			}
			d := prepare(t)
			open := func() engine.Engine {
				e, err := registry.New(name, d.config)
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
			scenario(t, d, open)
		})
	}
}

// turn is the result of one Engine.Turn.
type turn struct {
	session string
	answer  string
	events  []engine.Event
	err     error
}

func run(ctx context.Context, e engine.Engine, session, text string) turn {
	return runRequest(ctx, e, engine.Request{Session: session, Text: text})
}

func runRequest(ctx context.Context, e engine.Engine, req engine.Request) turn {
	var r turn
	r.session, r.answer, r.err = e.Turn(ctx, req, func(ev engine.Event) { r.events = append(r.events, ev) })
	return r
}

// answer runs a turn that must succeed and returns its session and answer.
func answer(t *testing.T, e engine.Engine, session, text string) (string, string) {
	t.Helper()
	r := run(t.Context(), e, session, text)
	if r.err != nil {
		t.Fatalf("turn %q: %v", text, r.err)
	}
	return r.session, r.answer
}

func assertAnswer(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("answer %q, want %q", got, want)
	}
}

func TestEngineAnswersATurn(t *testing.T) {
	eachAdapter(t, func(t *testing.T, _ double, open func() engine.Engine) {
		session, got := answer(t, open(), "", "hello")
		assertAnswer(t, got, "echo: hello")
		if session == "" {
			t.Error("session identifier is empty")
		}
	})
}

func TestEngineStreamsThoughtAndText(t *testing.T) {
	eachAdapter(t, func(t *testing.T, _ double, open func() engine.Engine) {
		r := run(t.Context(), open(), "", "hello")
		if r.err != nil {
			t.Fatal(r.err)
		}
		if len(r.events) < 2 || r.events[0] != (engine.Event{Kind: engine.Thought, Text: "thinking: hello"}) {
			t.Fatalf("events %+v do not start with the thought %q", r.events, "thinking: hello")
		}
		var text strings.Builder
		for _, ev := range r.events[1:] {
			if ev.Kind != engine.Text {
				t.Fatalf("event %+v after the thought is not text", ev)
			}
			text.WriteString(ev.Text)
		}
		if text.String() != "echo: hello" {
			t.Errorf("text chunks concatenate to %q, want %q", text.String(), "echo: hello")
		}
	})
}

func TestEngineKeepsASession(t *testing.T) {
	eachAdapter(t, func(t *testing.T, _ double, open func() engine.Engine) {
		e := open()
		session, _ := answer(t, e, "", "one")
		answer(t, e, session, "two")
		_, got := answer(t, e, session, "!history")
		assertAnswer(t, got, "echo: one|two")
	})
}

func TestEngineResumesASessionInANewProcess(t *testing.T) {
	eachAdapter(t, func(t *testing.T, _ double, open func() engine.Engine) {
		first := open()
		session, _ := answer(t, first, "", "one")
		if err := first.Close(); err != nil {
			t.Fatal(err)
		}
		_, got := answer(t, open(), session, "!history")
		assertAnswer(t, got, "echo: one")
	})
}

func TestEngineRunsSessionsSideBySide(t *testing.T) {
	eachAdapter(t, func(t *testing.T, d double, open func() engine.Engine) {
		e := open()
		release := d.hold(t, "a")
		held := make(chan turn, 1)
		go func() { held <- run(t.Context(), e, "", "!hold a") }()

		_, got := answer(t, e, "", "hello")
		assertAnswer(t, got, "echo: hello")
		select {
		case r := <-held:
			t.Fatalf("the held turn ended before its release: %+v", r)
		default:
		}

		release()
		r := <-held
		if r.err != nil {
			t.Fatal(r.err)
		}
		assertAnswer(t, r.answer, "echo: !hold a")
	})
}

func TestEngineRejectsAPermissionRequest(t *testing.T) {
	eachAdapter(t, func(t *testing.T, _ double, open func() engine.Engine) {
		e := open()
		r := run(t.Context(), e, "", "!act")
		if r.err == nil || r.err.Error() != "the model tried to use a tool; tools are not available yet." {
			t.Fatalf("error %v, want %q", r.err, "the model tried to use a tool; tools are not available yet.")
		}
		_, got := answer(t, e, r.session, "hello")
		assertAnswer(t, got, "echo: hello")
	})
}

func TestEngineReportsARuntimeFailure(t *testing.T) {
	eachAdapter(t, func(t *testing.T, _ double, open func() engine.Engine) {
		e := open()
		r := run(t.Context(), e, "", "!fail")
		if r.err == nil {
			t.Fatalf("turn returned %q and no error", r.answer)
		}
		_, got := answer(t, e, r.session, "hello")
		assertAnswer(t, got, "echo: hello")
	})
}

func TestEngineReportsARuntimeThatExits(t *testing.T) {
	eachAdapter(t, func(t *testing.T, _ double, open func() engine.Engine) {
		e := open()
		r := run(t.Context(), e, "", "!exit")
		if r.err == nil {
			t.Fatalf("turn returned %q and no error", r.answer)
		}
		_, got := answer(t, e, r.session, "!history")
		assertAnswer(t, got, "echo: !exit")
	})
}

func TestEngineReportsAnUnknownSession(t *testing.T) {
	eachAdapter(t, func(t *testing.T, _ double, open func() engine.Engine) {
		r := run(t.Context(), open(), "00000000-0000-0000-0000-000000000000", "hello")
		if !errors.Is(r.err, engine.ErrSessionLost) {
			t.Fatalf("error %v, want %v", r.err, engine.ErrSessionLost)
		}
	})
}

func TestEnginePassesTheSystemText(t *testing.T) {
	eachAdapter(t, func(t *testing.T, _ double, open func() engine.Engine) {
		r := runRequest(t.Context(), open(), engine.Request{Text: "!system", System: "be brief"})
		if r.err != nil {
			t.Fatal(r.err)
		}
		assertAnswer(t, r.answer, "echo: be brief")
	})
}

// toolTurn runs a turn with the text in a new session whose one tool server is a tool server double named t.
func toolTurn(t *testing.T, open func() engine.Engine, text string) string {
	t.Helper()
	server := engine.ToolServer{Name: "t", URL: tools.Start(t, "t", "")}
	r := runRequest(t.Context(), open(), engine.Request{Text: text, Tools: []engine.ToolServer{server}})
	if r.err != nil {
		t.Fatal(r.err)
	}
	return r.answer
}

func TestEngineCallsAToolOfAToolServer(t *testing.T) {
	eachAdapter(t, func(t *testing.T, _ double, open func() engine.Engine) {
		assertAnswer(t, toolTurn(t, open, "!tool t hi"), "tool: t: hi")
	})
}

func TestEngineReportsAToolError(t *testing.T) {
	eachAdapter(t, func(t *testing.T, _ double, open func() engine.Engine) {
		assertAnswer(t, toolTurn(t, open, "!tool t boom"), "tool failed: boom")
	})
}

func TestEngineCannotCallAToolServerTheSessionDoesNotHave(t *testing.T) {
	eachAdapter(t, func(t *testing.T, _ double, open func() engine.Engine) {
		assertAnswer(t, toolTurn(t, open, "!tool u hi"), "echo: no tool server u")
	})
}
