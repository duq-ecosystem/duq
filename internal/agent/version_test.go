package agent

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/identity"
	identitypg "github.com/duq-ecosystem/duq/internal/identity/postgres"
	"github.com/duq-ecosystem/duq/internal/inbox"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/journal/postgres"
)

// versionOf returns the version name whose notes are the note alone, and records in asked the version each request
// of the notes names.
func versionOf(name, note string, asked *[]string) Version {
	return Version{Name: name, Notes: func(last string) ([]Note, error) {
		*asked = append(*asked, last)
		return []Note{{Version: name, Text: note}}, nil
	}}
}

// consumeUntilMark puts a mark of the owner into the inbox after everything put so far, and runs the consumer of the
// agent until the mark is in the journal: the inbox hands its inputs over one at a time, in order.
func consumeUntilMark(t *testing.T, a *Agent, in inbox.Inbox) {
	t.Helper()
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	if err := in.Put(ctx, inbox.Input{Origin: "telegram:mark", Channel: "telegram", Address: owner, Text: "mark"}); err != nil {
		t.Fatal(err)
	}
	consumed := make(chan error, 1)
	go func() { consumed <- a.consume(ctx) }()
	for {
		select {
		case <-a.wake:
		case err := <-consumed:
			t.Fatalf("consume ended with %v before the mark reached the journal", err)
		}
		events, err := a.journal.Read(ctx, 0)
		if err != nil {
			t.Fatal(err)
		}
		if events[len(events)-1].Origin == "telegram:mark" {
			stop()
			if err := <-consumed; err != nil {
				t.Fatal(err)
			}
			return
		}
	}
}

// start starts the agent and, when the start has the runner greet the owner, greets as the runner does.
func start(t *testing.T, a *Agent) error {
	t.Helper()
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		return err
	}
	select {
	case <-a.signedIn:
	default:
		t.Fatal("the start of an agent whose engine is signed in did not have the runner greet the owner")
	}
	return a.greet(ctx)
}

// inputsOf returns the data of the input.received events of the journal whose origin is the origin.
func inputsOf(t *testing.T, j journal.Journal, origin string) []inputData {
	t.Helper()
	events, err := j.Read(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	var out []inputData
	for _, e := range events {
		if e.Type == inputReceived && e.Origin == origin {
			var d inputData
			if err := json.Unmarshal(e.Data, &d); err != nil {
				t.Fatal(err)
			}
			out = append(out, d)
		}
	}
	return out
}

// greeted appends the delivered turn of the input of the version, as the greeting of an earlier start leaves it.
func greeted(t *testing.T, j journal.Journal, name string) {
	t.Helper()
	e := mustEvent(t, 0, inputReceived, inputData{Channel: "telegram", Address: owner, Message: dialog.Message{
		Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "notice"}},
	}})
	e.Origin = "version:" + name
	seq := appendEvent(t, j, e)
	appendEvent(t, j, mustEvent(t, seq, turnStarted, struct{}{}))
	appendEvent(t, j, mustEvent(t, seq, turnFinished, finishedData{Error: "the model did not answer."}))
	appendEvent(t, j, mustEvent(t, seq, answerDelivered, struct{}{}))
}

func TestTheStartPutsTheInputOfItsVersion(t *testing.T) {
	pool := newDatabase(t)
	j := postgres.New(pool)
	in, _ := newInbox(t)
	ch := unreachable(t)
	ids := withOwner(t, pool)
	user, _, _, err := ids.Owner(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var asked []string
	a := New(discard, nil, j, in, ids, Limits{Tokens: 100}, versionOf("1.2.3.4", "Reads voice messages.", &asked), signedIn(pool, ch), ch)

	if err := start(t, a); err != nil {
		t.Fatal(err)
	}
	consumeUntilMark(t, a, in)

	inputs := inputsOf(t, j, "version:1.2.3.4")
	if len(inputs) != 1 {
		t.Fatalf("the journal holds %d inputs of version:1.2.3.4, want one", len(inputs))
	}
	if d := inputs[0]; d.Channel != "telegram" || d.Address != owner || d.User != user.ID {
		t.Fatalf("the input names %s, %s and the user %s, want telegram, %s and the owner %s", d.Channel, d.Address, d.User, owner, user.ID)
	}
	if text := inputs[0].Message.Text(); !strings.Contains(text, "1.2.3.4") || !strings.Contains(text, "Reads voice messages.") {
		t.Fatalf("the text of the input is %q, want the version and its notes", text)
	}
	if got := types(t, j); slices.Contains(got, ownerGreeted) {
		t.Fatalf("the journal holds %v, want no %s", got, ownerGreeted)
	}
	if len(asked) != 1 || asked[0] != "" {
		t.Fatalf("the notes were asked since %q, want since no version", asked)
	}
}

func TestASecondStartOnTheSameVersionAppendsNothing(t *testing.T) {
	pool := newDatabase(t)
	j := postgres.New(pool)
	in, _ := newInbox(t)
	ch := unreachable(t)
	greeted(t, j, "1.2.3.4")
	var asked []string
	a := New(discard, nil, j, in, withOwner(t, pool), Limits{Tokens: 100}, versionOf("1.2.3.4", "n", &asked), signedIn(pool, ch), ch)

	if err := start(t, a); err != nil {
		t.Fatal(err)
	}
	consumeUntilMark(t, a, in)

	if n := len(inputsOf(t, j, "version:1.2.3.4")); n != 1 {
		t.Fatalf("the journal holds %d inputs of version:1.2.3.4, want one", n)
	}
}

func TestTheNotesAreAskedSinceTheLastVersionGreeted(t *testing.T) {
	pool := newDatabase(t)
	j := postgres.New(pool)
	in, _ := newInbox(t)
	ch := unreachable(t)
	greeted(t, j, "1.1.0.0")
	greeted(t, j, "1.0.0.0")
	var asked []string
	a := New(discard, nil, j, in, withOwner(t, pool), Limits{Tokens: 100}, versionOf("1.2.0.0", "n", &asked), signedIn(pool, ch), ch)

	if err := start(t, a); err != nil {
		t.Fatal(err)
	}

	if len(asked) != 1 || asked[0] != "1.0.0.0" {
		t.Fatalf("the notes were asked since %q, want since 1.0.0.0, the latest greeted in the journal", asked)
	}
}

func TestTheTextHoldsEveryNoteUnderItsVersion(t *testing.T) {
	pool := newDatabase(t)
	j := postgres.New(pool)
	in, _ := newInbox(t)
	ch := unreachable(t)
	ver := Version{Name: "1.2.0.0", Notes: func(string) ([]Note, error) {
		return []Note{{Version: "1.1.0.0", Text: "b"}, {Version: "1.2.0.0", Text: "c"}}, nil
	}}
	a := New(discard, nil, j, in, withOwner(t, pool), Limits{Tokens: 100}, ver, signedIn(pool, ch), ch)

	if err := start(t, a); err != nil {
		t.Fatal(err)
	}
	consumeUntilMark(t, a, in)

	inputs := inputsOf(t, j, "version:1.2.0.0")
	if len(inputs) != 1 {
		t.Fatalf("the journal holds %d inputs of version:1.2.0.0, want one", len(inputs))
	}
	if text := inputs[0].Message.Text(); !strings.HasSuffix(text, "Version 1.1.0.0:\nb\n\nVersion 1.2.0.0:\nc\n") {
		t.Fatalf("the text of the input is %q, want the notes of 1.1.0.0 and then 1.2.0.0, each under its version", text)
	}
}

func TestTheInputNamesTheDefaultChannelAmongTheOwnersAccounts(t *testing.T) {
	pool := newDatabase(t)
	j := postgres.New(pool)
	in, _ := newInbox(t)
	ch := unreachable(t)
	ids := identitypg.New(pool)
	ctx := context.Background()
	for _, account := range []identity.Account{
		{Channel: "other", ExternalID: "9", Address: "9"},
		{Channel: "telegram", ExternalID: owner, Address: owner},
	} {
		if _, err := ids.PairOwner(ctx, account); err != nil {
			t.Fatal(err)
		}
	}
	var asked []string
	a := New(discard, nil, j, in, ids, Limits{Tokens: 100}, versionOf("1.2.3.4", "n", &asked), signedIn(pool, ch), ch)

	if err := start(t, a); err != nil {
		t.Fatal(err)
	}
	consumeUntilMark(t, a, in)

	inputs := inputsOf(t, j, "version:1.2.3.4")
	if len(inputs) != 1 {
		t.Fatalf("the journal holds %d inputs of version:1.2.3.4, want one", len(inputs))
	}
	if d := inputs[0]; d.Channel != "telegram" || d.Address != owner {
		t.Fatalf("the input names %s at %s, want telegram at %s", d.Channel, d.Address, owner)
	}
}

func TestADefaultChannelWithoutAnAccountStopsTheStart(t *testing.T) {
	pool := newDatabase(t)
	j := postgres.New(pool)
	in, stream := newInbox(t)
	ch := unreachable(t)
	ids := identitypg.New(pool)
	if _, err := ids.PairOwner(context.Background(), identity.Account{Channel: "other", ExternalID: "9", Address: "9"}); err != nil {
		t.Fatal(err)
	}
	var asked []string
	a := New(discard, nil, j, in, ids, Limits{Tokens: 100}, versionOf("1.2.3.4", "n", &asked), signedIn(pool, ch), ch)

	err := start(t, a)

	if err == nil || err.Error() != "the owner has no account in the default channel telegram" {
		t.Fatalf("Start returned %v, want the error that the owner has no account in the default channel telegram", err)
	}
	if n := stored(t, stream); n != 0 {
		t.Fatalf("the inbox holds %d inputs, want none", n)
	}
}

func TestAJournalWithOwnerGreetedStarts(t *testing.T) {
	pool := newDatabase(t)
	j := postgres.New(pool)
	in, stream := newInbox(t)
	ch := unreachable(t)
	appendEvent(t, j, mustEvent(t, 0, ownerGreeted, map[string]string{"channel": "telegram"}))
	var asked []string
	a := New(discard, nil, j, in, withOwner(t, pool), Limits{Tokens: 100}, versionOf("1.2.3.4", "n", &asked), signedIn(pool, ch), ch)

	if err := start(t, a); err != nil {
		t.Fatal(err)
	}

	if n := stored(t, stream); n != 1 {
		t.Fatalf("the inbox holds %d inputs, want the input of the version", n)
	}
}

func TestNotesThatCannotBeReadStopTheStart(t *testing.T) {
	pool := newDatabase(t)
	j := postgres.New(pool)
	in, stream := newInbox(t)
	ch := unreachable(t)
	ver := Version{Name: "1.2.3.4", Notes: func(string) ([]Note, error) { return nil, errors.New("version 1.2.3.4 has no notes") }}
	a := New(discard, nil, j, in, withOwner(t, pool), Limits{Tokens: 100}, ver, signedIn(pool, ch), ch)

	err := start(t, a)

	if err == nil || !strings.Contains(err.Error(), "version 1.2.3.4 has no notes") {
		t.Fatalf("Start returned %v, want the error of the notes", err)
	}
	if n := stored(t, stream); n != 0 {
		t.Fatalf("the inbox holds %d inputs, want none", n)
	}
}
