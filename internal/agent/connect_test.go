package agent

import (
	"slices"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
)

func TestTheOwnerIsToldATextInTheDefaultChannel(t *testing.T) {
	t.Parallel()
	ch := &approvalChannel{plainChannel: plainChannel{name: "telegram"}}
	a := newAgent(t, Parts{Journal: journaltest.New(), Identity: paired(t), Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})
	if err := a.Start(t.Context()); err != nil {
		t.Fatal(err)
	}

	err := a.Tell(t.Context(), "Srv is signed in.")

	if want := []sentText{{owner, "Srv is signed in."}}; err != nil || !slices.Equal(ch.Sent(), want) {
		t.Fatalf("Tell returned %v and sent %q, want %q", err, sentTexts(ch.Sent()), sentTexts(want))
	}
}

func TestAFailedTellKeepsTheTextOutOfItsError(t *testing.T) {
	t.Parallel()
	ch := newRefusingChannel()
	a := newAgent(t, Parts{Journal: journaltest.New(), Identity: paired(t), Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})
	if err := a.Start(t.Context()); err != nil {
		t.Fatal(err)
	}

	err := a.Tell(t.Context(), "Sign in at the link.")

	if err == nil || strings.Contains(err.Error(), "Sign in at the link.") {
		t.Fatalf("Tell returned %v, want an error without the text", err)
	}
}
