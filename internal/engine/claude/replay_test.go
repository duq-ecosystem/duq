package claude

import (
	"errors"
	"io"
	"reflect"
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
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
				Usage:   dialog.Usage{InputTokens: 448, OutputTokens: 30}, Session: answeredSession,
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
		{Message: engine.Message(true, "I'm going to answer with the word \"two.\"\n\n", "two"), Usage: dialog.Usage{InputTokens: 448, OutputTokens: 18}, Session: keptSession},
	}
	if got := []engine.Reply{first, second}; err != nil || !reflect.DeepEqual(got, want) || len(*commands) != 1 {
		t.Errorf("two steps on the recording = %+v, %v after %d starts; want %+v, nil after one start", got, err, len(*commands), want)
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

	if !errors.Is(err, errNoResult) {
		t.Errorf("Step on the recording = %+v, %v; want %v", reply, err, errNoResult)
	}
}
