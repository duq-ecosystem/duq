package conformance

import (
	"errors"
	"log/slog"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/registry"
)

// engineDoubles maps an engine adapter name to the configuration that points the adapter at the double of its
// runtime.
var engineDoubles = map[string]func(t *testing.T) engine.Config{
	"antigravity": func(t *testing.T) engine.Config {
		return engine.Config{
			Model:   "gemini-4-neon-high",
			Command: filepath.Join(binDir, "antigravity", "agy"),
			Dir:     t.TempDir(),
			Log:     slog.New(slog.NewTextHandler(t.Output(), nil)),
		}
	},
}

// engineHarness is an engine adapter whose runtime is the double.
type engineHarness struct {
	// open returns a new engine of the adapter; every engine of one harness shares the runtime's directory.
	open func() engine.Engine
	// signIn runs the sign-in of the runtime through the adapter.
	signIn func()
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
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			prepare, ok := engineDoubles[name]
			if !ok {
				t.Fatalf("engine adapter %s has no double in the conformance suite", name)
			}
			cfg := prepare(t)
			adapter, err := registry.Get(name)
			if err != nil {
				t.Fatal(err)
			}
			scenario(t, engineHarness{
				open: func() engine.Engine {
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
				},
				signIn: func() {
					stdio := engine.Stdio{In: strings.NewReader(""), Out: t.Output(), Err: t.Output()}
					if err := adapter.Login(t.Context(), cfg, stdio); err != nil {
						t.Fatalf("sign-in: %v", err)
					}
				},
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
		if r.Session == "" {
			t.Error("session is empty")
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
