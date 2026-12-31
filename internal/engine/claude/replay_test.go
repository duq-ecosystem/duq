package claude

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/engine/process"
	"github.com/duq-ecosystem/duq/internal/engine/process/processtest"
)

const (
	// answeredSession is the session of the recordings answer and resumed.
	answeredSession = "360513b9-6184-4833-a6e4-fa6dddbdf6b0"
	// keptSession is the session of the recording kept.
	keptSession = "8ceb54d4-4e4e-4017-802b-c743766ca349"
)

// Pipeline: A recorded answer of the Claude CLI is the reply.
func TestARecordedAnswerOfTheCLIIsTheReply(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		// recording is the output of a CLI that answered one user message: in a new session, and in the session of
		// that answer, resumed by a new process.
		recording, session, flag string
		want                     engine.Reply
	}{
		{
			recording: "answer", flag: "--session-id",
			want: engine.Reply{Message: engine.Message(false, "", "One"), Usage: dialog.Usage{InputTokens: 436, OutputTokens: 3}, Session: answeredSession},
		},
		{
			recording: "resumed", session: answeredSession, flag: "--resume",
			want: engine.Reply{
				Message: engine.Message(true, "I'm reading that the user wants the word \"two\" back, and the system wants exactly that wording with nothing extra.\n\n", "Two"),
				Usage:   dialog.Usage{InputTokens: 448, OutputTokens: 30, ReasoningOutputTokens: 26}, Session: answeredSession,
			},
		},
	} {
		t.Run(c.recording, func(t *testing.T) {
			t.Parallel()
			e, commands := scripted(t, enginetest.Kept("token"), recorded(t, c.recording))
			req := hello
			req.Session = c.session

			reply, err := e.Step(t.Context(), req)

			if err != nil || !reflect.DeepEqual(reply, c.want) || len(*commands) != 1 || !slices.Contains((*commands)[0].args, c.flag) {
				t.Errorf("Step on the recording = %+v, %v after the starts %q; want %+v, nil after one start with %s", reply, err, *commands, c.want, c.flag)
			}
		})
	}
}

// Pipeline: The recorded CLI answers a second message of its session in the process of the first.
func TestTheRecordedCLIAnswersASecondMessageInTheProcessOfTheFirst(t *testing.T) {
	t.Parallel()
	e, commands := scripted(t, enginetest.Kept("token"), recorded(t, "kept"))
	first, err := e.Step(t.Context(), hello)
	if err != nil {
		t.Fatalf("Step(hello) on the recording = %v; want nil", err)
	}
	req := hello
	req.Session = first.Session

	second, err := e.Step(t.Context(), req)

	want := []engine.Reply{
		{Message: engine.Message(false, "", "one"), Usage: dialog.Usage{InputTokens: 436, OutputTokens: 3}, Session: keptSession},
		{Message: engine.Message(true, "I'm going to answer with the word \"two.\"\n\n", "two"), Usage: dialog.Usage{InputTokens: 448, OutputTokens: 18, ReasoningOutputTokens: 15}, Session: keptSession},
	}
	if got := []engine.Reply{first, second}; err != nil || !reflect.DeepEqual(got, want) || len(*commands) != 1 {
		t.Errorf("two steps on the recording = %+v, %v after %d starts; want %+v, nil after one start", got, err, len(*commands), want)
	}
}

// exchange is one line of a recording of messages that join a step: what the adapter (duq) or the CLI (runtime) wrote.
type exchange struct {
	From    string          `json:"from"`
	Message json.RawMessage `json:"message"`
}

// exchanged returns the lines of the recording named name of messages that join a step.
func exchanged(t *testing.T, name string) []exchange {
	t.Helper()
	lines := recorded(t, name)
	out := make([]exchange, len(lines))
	for i, l := range lines {
		if err := json.Unmarshal([]byte(l), &out[i]); err != nil {
			t.Fatalf("the line %q of the recording %s: %v", l, name, err)
		}
	}
	return out
}

// Pipeline: A recorded message during a tool is read before the one result.
// Pipeline: Recorded messages during an answer are read after its result.
func TestRecordedMessagesThatJoinAStepAreReadAndCounted(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		recording, begins, ends string
		usage                   dialog.Usage
	}{
		{
			recording: "joined-tool", begins: "MANGO: React's reconciler", ends: "like the DOM. PINEAPPLE",
			usage: dialog.Usage{InputTokens: 5703, OutputTokens: 198, CacheReadInputTokens: 5273, CacheCreationInputTokens: 424, ReasoningOutputTokens: 35},
		},
		{
			recording: "joined-answer", begins: "**The Sea**\n\nThe sea is the oldest storyteller", ends: ".\n\nParis.\n\nRome.",
			usage: dialog.Usage{InputTokens: 5379, OutputTokens: 228, CacheReadInputTokens: 2565, CacheCreationInputTokens: 2808},
		},
	} {
		t.Run(c.recording, func(t *testing.T) {
			t.Parallel()
			lines := exchanged(t, c.recording)
			messages := make(chan dialog.Message)
			in := make(input, len(lines))
			e := newEngine(adapter.Config{
				Model: "model", Timeout: time.Minute, Log: slog.New(slog.DiscardHandler), Credentials: enginetest.Kept("token"),
				Place: adapter.Place{Command: "/runtime/claude", Dir: t.TempDir()},
			}, (&processtest.Bridge{}).Listen)
			e.Start = processtest.Spawn(func([]string, []string) *process.Process {
				proc, out := processtest.Awaiting(e.Config.Log, in)
				go func() {
					for i, l := range lines {
						if l.From == "runtime" {
							writeLines(out, []string{string(l.Message)})
							continue
						}
						// The first message is the context of the step, which is the test's own.
						want := texts(t, l.Message)
						if i > 0 {
							messages <- dialog.TextMessage(dialog.User, want[0])
						}
						if got := texts(t, <-in); i > 0 && !slices.Equal(got, want) {
							t.Errorf("the adapter wrote the message %q; want %q", got, want)
						}
					}
				}()
				return proc
			})
			req := hello
			req.Joining = messages

			reply, err := e.Step(t.Context(), req)

			text := reply.Message.Text()
			if err != nil || reply.Joined != 2 || reply.Usage != c.usage || !strings.HasPrefix(text, c.begins) || !strings.HasSuffix(text, c.ends) {
				t.Errorf("Step on the recording = %+v, %v; want a text from %q to %q, the usage %+v and 2 joined", reply, err, c.begins, c.ends, c.usage)
			}
			if err := e.Close(); err != nil {
				t.Errorf("Close: %v", err)
			}
		})
	}
}

// Pipeline: A recorded CLI ended while the model writes fails the step without a result.
func TestARecordedCLIEndedWhileTheModelWritesFailsTheStep(t *testing.T) {
	t.Parallel()
	lines := recorded(t, "terminated")
	e, _ := writing(t, enginetest.Kept("token"), func(_ int, out *io.PipeWriter) {
		writeLines(out, lines)
		// The CLI has exited: its output ends.
		if err := out.Close(); err != nil {
			t.Errorf("closing the output: %v", err)
		}
	})

	reply, err := e.Step(t.Context(), hello)

	wantUsage := dialog.Usage{InputTokens: 445, OutputTokens: 8}
	if !errors.Is(err, errNoResult) || reply.Usage != wantUsage {
		t.Errorf("Step on the recording = %+v, %v; want usage %+v and %v", reply, err, wantUsage, errNoResult)
	}
}
