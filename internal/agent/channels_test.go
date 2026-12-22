package agent

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	"github.com/duq-ecosystem/duq/internal/command"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// both returns the channels one and two and the parts of an agent that runs both with approvals, whose default
// channel is the one named, and whose owner has an account in each, at the address at-<channel>.
func both(t *testing.T, defaultChannel string) (one, two *channeltest.Channel, p Parts) {
	t.Helper()
	one, two = channeltest.New("one"), channeltest.New("two")
	p = parts(t, one.Approvals())
	ids := identitytest.New()
	for _, name := range []string{"one", "two"} {
		if err := ids.PairOwner(t.Context(), identity.Account{Channel: name, ExternalID: owner, Address: "at-" + name}); err != nil {
			t.Fatal(err)
		}
	}
	p.Channels, p.Identity, p.DefaultChannel = append(p.Channels, two.Approvals()), ids, defaultChannel
	return one, two, p
}

// from is the message id of the owner with the text, sent in the channel.
func from(ch *channeltest.Channel, id, text string) channel.Inbound {
	return channel.Inbound{ID: id, Sender: owner, Address: "at-" + ch.Name(), Text: text}
}

func TestPipelineTwoChannelsAreOneQueue(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		one, two, p := both(t, "one")
		stop := running(t, p)

		say(t, two, from(two, "7", "first"))
		if got, want := two.Calls(), []string{"send at-two: ok"}; !slices.Equal(got, want) || len(one.Calls()) != 0 {
			t.Errorf("after first, two was called %q and one %q; want %q and no call", got, one.Calls(), want)
		}
		say(t, one, from(one, "8", "second"))

		if err := stop(); err != nil {
			t.Errorf("Run() = %v; want nil", err)
		}
		if got, want := one.Calls(), []string{"send at-one: ok"}; !slices.Equal(got, want) || len(two.Calls()) != 1 {
			t.Errorf("after second, one was called %q and two %q; want %q and nothing more in two", got, two.Calls(), want)
		}
		want := []string{
			`{"kind":"message","channel":"two","address":"at-two","user":"owner","message":{"role":"user","parts":[{"type":"text","content":"first"}]}}`,
			`{"kind":"message","channel":"one","address":"at-one","user":"owner","message":{"role":"user","parts":[{"type":"text","content":"second"}]}}`,
		}
		if got := data(t, p.Journal, inputReceived)[1:]; !slices.Equal(got, want) {
			t.Errorf("the journal keeps the inputs %s; want %s", got, want)
		}
	})
}

func TestPipelineATurnOfAnotherChannelShowsItsCardInTheDefaultChannel(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		one, two, p := both(t, "one")
		p.Gate, p.Engine = approval.NewGate(deleteNote(tools.Result{}, nil)), callingDeleteNote("Waiting.")

		serve(t, p, two, from(two, "7", "delete old.md"))

		if got, want := one.Calls(), []string{`card at-one: 4-1 delete_note {"path":"old.md"}`}; !slices.Equal(got, want) {
			t.Errorf("the channel one was called %q; want %q", got, want)
		}
		if got, want := two.Calls(), []string{"send at-two: Waiting."}; !slices.Equal(got, want) {
			t.Errorf("the channel two was called %q; want %q", got, want)
		}
	})
}

func TestPipelineACommandCutShortIsResumedInTheChannelItWasCalledFrom(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		one, two, p := both(t, "two")
		called := mustEvent(t, 0, commandReceived, commandData{Channel: "one", Address: "at-one", Command: "probe"})
		called.Origin = "one:7"
		add(t, p.Journal, called)
		p.Commands = []command.Command{&resuming{}}

		serve(t, p, one)

		if got, want := one.Calls(), []string{"send at-one: resumed"}; !slices.Equal(got, want) || len(two.Calls()) != 0 {
			t.Errorf("one was called %q and two %q; want %q and no call", got, two.Calls(), want)
		}
		if got := data(t, p.Journal, commandEnded); !slices.Equal(got, []string{`{"id":"one:7"}`}) {
			t.Errorf("the journal ended %s; want the command one:7", got)
		}
	})
}

// shownInOne appends to the journal the delivered turn of a message in the channel one whose model asked the approval
// 1-1 of delete_note, shown in one as the message m7 and not decided.
func shownInOne(t *testing.T, j journal.Journal) {
	t.Helper()
	seq := add(t, j, input(t, "one:6", inputData{
		Kind: kindMessage, Channel: "one", Address: "at-one", Message: dialog.TextMessage(dialog.User, "please act"),
	}))
	add(t, j, mustEvent(t, seq, turnStarted, noData{}))
	add(t, j, mustEvent(t, seq, modelReplied, repliedData{Message: dialog.TextMessage(dialog.Assistant, "Waiting.")}))
	add(t, j, mustEvent(t, seq, approvalRequested, approvalRequestedData{
		ID: "1-1", Tool: "delete_note", Description: "Deletes a note.", Arguments: json.RawMessage(`{"path":"old.md"}`),
		Channel: "one", Address: "at-one",
	}))
	add(t, j, mustEvent(t, seq, turnFinished, finishedData{}))
	add(t, j, mustEvent(t, seq, answerDelivered, noData{}))
	add(t, j, mustEvent(t, seq, approvalShown, approvalShownData{ID: "1-1", MessageID: "m7"}))
}

func TestPipelineACardIsClosedInTheChannelItWasShownIn(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		one, two, p := both(t, "two")
		shownInOne(t, p.Journal)
		p.Gate = approval.NewGate(deleteNote(tools.Result{}, nil))
		pressed := press("9", "1-1", true)
		pressed.Address = "at-one"

		serve(t, p, one, pressed)

		if got, want := one.Calls(), []string{"resolve at-one m7", "send at-one: ok"}; !slices.Equal(got, want) || len(two.Calls()) != 0 {
			t.Errorf("one was called %q and two %q; want %q and no call", got, two.Calls(), want)
		}
	})
}

func TestACardOfAChannelTheCoreDoesNotRunIsLoggedAndItsApprovalDecided(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		_, two, p := both(t, "two")
		p.Channels = []channel.Channel{two.Approvals()}
		logged := logs(&p)
		shownInOne(t, p.Journal)

		serve(t, p, two, from(two, "9", "never mind"))

		if got := logged(); strings.Count(got, `"level":"ERROR","msg":"approval card not closed"`) != 1 || !strings.Contains(got, `one`) {
			t.Errorf("the agent logged %s; want one error approval card not closed that names the channel one", got)
		}
		if got, want := data(t, p.Journal, approvalDecided), []string{`{"id":"1-1","status":"unanswered"}`}; !slices.Equal(got, want) {
			t.Errorf("the journal stores the decisions %s; want %s", got, want)
		}
		if got, want := two.Calls(), []string{"send at-two: ok"}; !slices.Equal(got, want) {
			t.Errorf("the channel two was called %q; want %q", got, want)
		}
	})
}
