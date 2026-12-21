package agent

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
)

func TestTheOwnerIsToldATextInTheDefaultChannel(t *testing.T) {
	t.Parallel()
	ch := channeltest.New("example")
	a := started(t, parts(t, ch.Approvals()))

	err := a.Tell(t.Context(), "Srv is signed in.")

	if want := []string{"send 4242: Srv is signed in."}; err != nil || !slices.Equal(ch.Calls(), want) {
		t.Fatalf("Tell returned %v and the channel was called %q, want %q", err, ch.Calls(), want)
	}
}

func TestAFailedTellKeepsTheTextOutOfItsError(t *testing.T) {
	t.Parallel()
	ch := channeltest.New("example")
	a := started(t, parts(t, ch.Approvals()))
	ch.Fail(errUnreachable)

	err := a.Tell(t.Context(), "Sign in at the link.")

	if err == nil || strings.Contains(err.Error(), "Sign in at the link.") {
		t.Fatalf("Tell returned %v, want an error without the text", err)
	}
}

func TestPipelineATextToldBeforeTheStartIsRefused(t *testing.T) {
	t.Parallel()
	ch, p := example(t)
	a, err := New(p)
	if err != nil {
		t.Fatal(err)
	}

	tell, run := a.Tell(t.Context(), "hello"), a.Run(t.Context())

	if !errors.Is(tell, errNotStarted) || !errors.Is(run, errNotStarted) || len(ch.Calls()) != 0 {
		t.Fatalf("Tell returned %v, Run %v, and the channel was called %q; want agent: not started and no call", tell, run, ch.Calls())
	}
}
