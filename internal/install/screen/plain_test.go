package screen_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/install"
	"github.com/duq-ecosystem/duq/internal/install/screen"
)

// tokenQuestion is the installer's token question.
var tokenQuestion = install.Question{
	Title:       "The chat bot token",
	Description: "Create a bot and paste its token.",
	Prompt:      "The chat bot token (create a bot first): ",
}

// engines are the installer's engine options.
var engines = []install.Option{
	{Name: "one", Description: "the first engine"},
	{Name: "two", Description: "the second engine"},
	{Name: "three", Description: "the third engine"},
}

// refusing refuses the answer bad and accepts any other.
func refusing(_ context.Context, answer string) (string, error) {
	if answer == "bad" {
		return "The chat refused this token.", nil
	}
	return "", nil
}

func TestPlainQuestionIsAskedAgainAfterARefusedAnswer(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	s := screen.NewPlain(strings.NewReader("bad\n good \n"), &out, io.Discard)
	answer, err := s.Ask(t.Context(), tokenQuestion, refusing)
	if err != nil {
		t.Fatalf("Ask(ctx, tokenQuestion, refusing) = %v; want nil", err)
	}
	if answer != "good" {
		t.Errorf("Ask(ctx, tokenQuestion, refusing) = %q; want %q", answer, "good")
	}
	want := tokenQuestion.Prompt + "The chat refused this token.\n" + tokenQuestion.Prompt
	if out.String() != want {
		t.Errorf("Ask printed %q; want %q", out.String(), want)
	}
}

func TestPlainQuestionWithoutAnAnswerFails(t *testing.T) {
	t.Parallel()
	s := screen.NewPlain(strings.NewReader(""), io.Discard, io.Discard)
	_, err := s.Ask(t.Context(), tokenQuestion, refusing)
	question := strings.TrimSpace(tokenQuestion.Prompt)
	if !errors.Is(err, install.ErrNoAnswer) || !strings.Contains(err.Error(), question) {
		t.Errorf("Ask(ctx, tokenQuestion, refusing) = %v; want %v naming %q", err, install.ErrNoAnswer, question)
	}
}

func TestPlainQuestionEndsWithTheErrorOfTheCheck(t *testing.T) {
	t.Parallel()
	failed := errors.New("channel unreachable")
	s := screen.NewPlain(strings.NewReader("token\n"), io.Discard, io.Discard)
	_, err := s.Ask(t.Context(), tokenQuestion, func(context.Context, string) (string, error) { return "", failed })
	if !errors.Is(err, failed) {
		t.Errorf("Ask(ctx, tokenQuestion, check) = %v; want %v", err, failed)
	}
}

func TestInterruptEndsAQuestionNobodyAnswers(t *testing.T) {
	t.Parallel()
	answers, unanswered := io.Pipe()
	t.Cleanup(func() {
		if err := unanswered.Close(); err != nil {
			t.Errorf("closing the answers: %v", err)
		}
	})
	ctx, interrupt := context.WithCancel(t.Context())
	interrupt()
	s := screen.NewPlain(answers, io.Discard, io.Discard)
	if _, err := s.Ask(ctx, tokenQuestion, refusing); !errors.Is(err, context.Canceled) {
		t.Errorf("Ask(interrupted ctx, tokenQuestion, refusing) = %v; want %v", err, context.Canceled)
	}
}

func TestTheQuestionAfterAnInterruptedOneGetsTheNextLine(t *testing.T) {
	t.Parallel()
	answers, typed := io.Pipe()
	ctx, interrupt := context.WithCancel(t.Context())
	interrupt()
	s := screen.NewPlain(answers, io.Discard, io.Discard)
	if _, err := s.Ask(ctx, tokenQuestion, refusing); !errors.Is(err, context.Canceled) {
		t.Fatalf("Ask(interrupted ctx, tokenQuestion, refusing) = %v; want %v", err, context.Canceled)
	}
	go func() {
		_, err := io.WriteString(typed, "token\n")
		typed.CloseWithError(err)
	}()
	if answer, err := s.Ask(t.Context(), tokenQuestion, refusing); err != nil || answer != "token" {
		t.Errorf("Ask(ctx, tokenQuestion, refusing) after the interrupted one = %q, %v; want %q, nil", answer, err, "token")
	}
}

func TestPlainChoiceListsTheOptionsByNumberAndAsksUntilANumberNamesOne(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	s := screen.NewPlain(strings.NewReader("7\n2\n"), &out, io.Discard)
	name, err := s.Choose(t.Context(), "Engine", engines)
	if err != nil {
		t.Fatalf("Choose(ctx, Engine, engines) = %v; want nil", err)
	}
	if name != "two" {
		t.Errorf("Choose(ctx, Engine, engines) = %q; want %q", name, "two")
	}
	want := "1) one\n2) two\n3) three\nEngine [1-3]: Engine [1-3]: "
	if out.String() != want {
		t.Errorf("Choose printed %q; want %q", out.String(), want)
	}
}

func TestPlainStepPrintsTheOutputOfItsCommandAndNothingOfItsOwn(t *testing.T) {
	t.Parallel()
	var out, errOut strings.Builder
	s := screen.NewPlain(strings.NewReader(""), &out, &errOut)
	if err := s.Header(); err != nil {
		t.Fatalf("Header() = %v; want nil", err)
	}
	err := s.Step(t.Context(), "Starting Duq", func(_ context.Context, stdout, stderr io.Writer) error {
		if _, err := fmt.Fprint(stdout, "noise\n"); err != nil {
			return err
		}
		_, err := fmt.Fprint(stderr, "progress\n")
		return err
	})
	if err != nil {
		t.Fatalf("Step(ctx, Starting Duq, command) = %v; want nil", err)
	}
	if err := s.Done("Duq is installed.", "It has written to you in the chat."); err != nil {
		t.Fatalf("Done(title, note) = %v; want nil", err)
	}
	if want := "noise\nDuq is installed.\n"; out.String() != want {
		t.Errorf("Header, Step and Done printed %q; want %q", out.String(), want)
	}
	if want := "progress\n"; errOut.String() != want {
		t.Errorf("Step printed %q to standard error; want %q", errOut.String(), want)
	}
}

func TestPlainStepReturnsTheErrorOfItsCommand(t *testing.T) {
	t.Parallel()
	failed := errors.New("exit status 1")
	s := screen.NewPlain(strings.NewReader(""), io.Discard, io.Discard)
	err := s.Step(t.Context(), "Starting Duq", func(context.Context, io.Writer, io.Writer) error { return failed })
	if !errors.Is(err, failed) {
		t.Errorf("Step(ctx, Starting Duq, command) = %v; want %v", err, failed)
	}
}

func TestPlainLinkAndWaitPrintOneLineEach(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	s := screen.NewPlain(strings.NewReader(""), &out, nil)
	if err := s.Link(t.Context(), "Open this link in the chat", "https://chat.example/start?ABCDEFGH"); err != nil {
		t.Fatalf("Link(ctx, prompt, link) = %v; want nil", err)
	}
	err := s.Wait(t.Context(), "Waiting for you in the chat", func(context.Context) (string, error) {
		return "Owner: Ann", nil
	})
	if err != nil {
		t.Fatalf("Wait(ctx, title, run) = %v; want nil", err)
	}
	if want := "Open this link in the chat: https://chat.example/start?ABCDEFGH\nOwner: Ann\n"; out.String() != want {
		t.Errorf("Link and Wait printed %q; want %q", out.String(), want)
	}
}

func TestPlainWaitReturnsTheErrorAndPrintsNothing(t *testing.T) {
	t.Parallel()
	failed := errors.New("no connection")
	var out strings.Builder
	s := screen.NewPlain(strings.NewReader(""), &out, nil)
	err := s.Wait(t.Context(), "Waiting for you in the chat", func(context.Context) (string, error) { return "", failed })
	if !errors.Is(err, failed) || out.String() != "" {
		t.Errorf("Wait(ctx, title, run) = %v and printed %q; want %v and nothing", err, out.String(), failed)
	}
}
