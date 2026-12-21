package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
)

// versionOf returns the version name whose notes are the note alone, and records in asked the version each request
// of the notes names.
func versionOf(name, note string, asked *[]string) Version {
	return Version{Name: name, Notes: func(last string) ([]Note, error) {
		*asked = append(*asked, last)
		return []Note{{Version: name, Text: note}}, nil
	}}
}

// start starts the agent and, when the start has the runner greet the owner, greets as the runner does.
func start(t *testing.T, a *Agent) error {
	t.Helper()
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		return err
	}
	select {
	case <-a.greeting:
	default:
		t.Fatal("the start did not have the runner greet the owner")
	}
	return a.greeter.greet(ctx)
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
	answered(t, j, kindVersion, "version:"+name)
}

// answered appends the delivered turn of an input of the kind with the origin.
func answered(t *testing.T, j journal.Journal, k kind, origin string) {
	t.Helper()
	e := mustEvent(t, 0, inputReceived, inputData{Kind: k, Channel: "example", Address: owner, Message: dialog.Message{
		Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "notice"}},
	}})
	e.Origin = origin
	seq := appendEvent(t, j, e)
	appendEvent(t, j, mustEvent(t, seq, turnStarted, struct{}{}))
	appendEvent(t, j, mustEvent(t, seq, turnFinished, finishedData{Error: "the model did not answer."}))
	appendEvent(t, j, mustEvent(t, seq, answerDelivered, struct{}{}))
}

func TestTheStartPutsTheInputOfItsVersion(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := newRefusingChannel()
	ids := paired(t)
	user, _, _, err := ids.Owner(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var asked []string
	a := newAgent(t, Parts{Journal: j, Identity: ids, Limits: Limits{Tokens: 100}, Version: versionOf("1.2.3.4", "Reads voice messages.", &asked), DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})

	if err := start(t, a); err != nil {
		t.Fatal(err)
	}

	inputs := inputsOf(t, j, "version:1.2.3.4")
	if len(inputs) != 1 {
		t.Fatalf("the journal holds %d inputs of version:1.2.3.4, want one", len(inputs))
	}
	if d := inputs[0]; d.Channel != "example" || d.Address != owner || d.User != user.ID {
		t.Fatalf("the input names %s, %s and the user %s, want example, %s and the owner %s", d.Channel, d.Address, d.User, owner, user.ID)
	}
	if inputs[0].Kind != "version" {
		t.Fatalf("the input of the version has the kind %q, want version", inputs[0].Kind)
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
	t.Parallel()
	j := journaltest.New()
	ch := newRefusingChannel()
	greeted(t, j, "1.2.3.4")
	var asked []string
	a := newAgent(t, Parts{Journal: j, Identity: paired(t), Limits: Limits{Tokens: 100}, Version: versionOf("1.2.3.4", "n", &asked), DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})

	if err := start(t, a); err != nil {
		t.Fatal(err)
	}

	if n := len(inputsOf(t, j, "version:1.2.3.4")); n != 1 {
		t.Fatalf("the journal holds %d inputs of version:1.2.3.4, want one", n)
	}
}

func TestTheNotesAreAskedSinceTheLastVersionGreeted(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := newRefusingChannel()
	greeted(t, j, "1.1.0.0")
	greeted(t, j, "1.0.0.0")
	var asked []string
	a := newAgent(t, Parts{Journal: j, Identity: paired(t), Limits: Limits{Tokens: 100}, Version: versionOf("1.2.0.0", "n", &asked), DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})

	if err := start(t, a); err != nil {
		t.Fatal(err)
	}

	if len(asked) != 1 || asked[0] != "1.0.0.0" {
		t.Fatalf("the notes were asked since %q, want since 1.0.0.0, the latest greeted in the journal", asked)
	}
}

func TestTheTextHoldsEveryNoteUnderItsVersion(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := newRefusingChannel()
	ver := Version{Name: "1.2.0.0", Notes: func(string) ([]Note, error) {
		return []Note{{Version: "1.1.0.0", Text: "b"}, {Version: "1.2.0.0", Text: "c"}}, nil
	}}
	a := newAgent(t, Parts{Journal: j, Identity: paired(t), Limits: Limits{Tokens: 100}, Version: ver, DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})

	if err := start(t, a); err != nil {
		t.Fatal(err)
	}

	inputs := inputsOf(t, j, "version:1.2.0.0")
	if len(inputs) != 1 {
		t.Fatalf("the journal holds %d inputs of version:1.2.0.0, want one", len(inputs))
	}
	if text := inputs[0].Message.Text(); !strings.HasSuffix(text, "Version 1.1.0.0:\nb\n\nVersion 1.2.0.0:\nc\n") {
		t.Fatalf("the text of the input is %q, want the notes of 1.1.0.0 and then 1.2.0.0, each under its version", text)
	}
}

func TestTheInputNamesTheDefaultChannelAmongTheOwnersAccounts(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := newRefusingChannel()
	ids := identitytest.New()
	ctx := context.Background()
	for _, account := range []identity.Account{
		{Channel: "other", ExternalID: "9", Address: "9"},
		{Channel: "example", ExternalID: owner, Address: owner},
	} {
		if _, err := ids.PairOwner(ctx, account); err != nil {
			t.Fatal(err)
		}
	}
	var asked []string
	a := newAgent(t, Parts{Journal: j, Identity: ids, Limits: Limits{Tokens: 100}, Version: versionOf("1.2.3.4", "n", &asked), DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})

	if err := start(t, a); err != nil {
		t.Fatal(err)
	}

	inputs := inputsOf(t, j, "version:1.2.3.4")
	if len(inputs) != 1 {
		t.Fatalf("the journal holds %d inputs of version:1.2.3.4, want one", len(inputs))
	}
	if d := inputs[0]; d.Channel != "example" || d.Address != owner {
		t.Fatalf("the input names %s at %s, want example at %s", d.Channel, d.Address, owner)
	}
}

func TestADefaultChannelWithoutAnAccountStopsTheStart(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := newRefusingChannel()
	ids := identitytest.New()
	if _, err := ids.PairOwner(context.Background(), identity.Account{Channel: "other", ExternalID: "9", Address: "9"}); err != nil {
		t.Fatal(err)
	}
	var asked []string
	a := newAgent(t, Parts{Journal: j, Identity: ids, Limits: Limits{Tokens: 100}, Version: versionOf("1.2.3.4", "n", &asked), DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})

	err := start(t, a)

	if err == nil || err.Error() != "the owner has no account in the default channel example" {
		t.Fatalf("Start returned %v, want the error that the owner has no account in the default channel example", err)
	}
	if got := types(t, j); len(got) != 0 {
		t.Fatalf("the journal holds %v, want nothing", got)
	}
}

func TestAJournalWithOwnerGreetedStarts(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := newRefusingChannel()
	appendEvent(t, j, mustEvent(t, 0, ownerGreeted, map[string]string{"channel": "example"}))
	var asked []string
	a := newAgent(t, Parts{Journal: j, Identity: paired(t), Limits: Limits{Tokens: 100}, Version: versionOf("1.2.3.4", "n", &asked), DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})

	if err := start(t, a); err != nil {
		t.Fatal(err)
	}

	if n := len(inputsOf(t, j, "version:1.2.3.4")); n != 1 {
		t.Fatalf("the journal holds %d inputs of version:1.2.3.4, want the input of the version", n)
	}
}

func TestNotesThatCannotBeReadStopTheStart(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := newRefusingChannel()
	ver := Version{Name: "1.2.3.4", Notes: func(string) ([]Note, error) { return nil, errors.New("version 1.2.3.4 has no notes") }}
	a := newAgent(t, Parts{Journal: j, Identity: paired(t), Limits: Limits{Tokens: 100}, Version: ver, DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})

	err := start(t, a)

	if err == nil || !strings.Contains(err.Error(), "version 1.2.3.4 has no notes") {
		t.Fatalf("Start returned %v, want the error of the notes", err)
	}
	if got := types(t, j); len(got) != 0 {
		t.Fatalf("the journal holds %v, want nothing", got)
	}
}

func TestTheGreetedVersionIsReadByTheKind(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := newRefusingChannel()
	answered(t, j, kindMessage, "version:9.9.9.9")
	var asked []string
	a := newAgent(t, Parts{Journal: j, Identity: paired(t), Limits: Limits{Tokens: 100}, Version: versionOf("1.2.3.4", "n", &asked), DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})

	if err := start(t, a); err != nil {
		t.Fatal(err)
	}

	if len(asked) != 1 || asked[0] != "" {
		t.Fatalf("the notes were asked since %q, want since no version", asked)
	}
	if n := len(inputsOf(t, j, "version:1.2.3.4")); n != 1 {
		t.Fatalf("the journal holds %d inputs of version:1.2.3.4, want one", n)
	}
}

func TestPipelineAnInputOfAnUnknownKindIsRefused(t *testing.T) {
	t.Parallel()
	for _, k := range []kind{"reminder", ""} {
		t.Run(string(k), func(t *testing.T) {
			t.Parallel()
			j := journaltest.New()
			ch := newRefusingChannel()
			for range 6 {
				appendEvent(t, j, mustEvent(t, 0, ownerGreeted, map[string]string{"channel": "example"}))
			}
			e := mustEvent(t, 0, inputReceived, inputData{Kind: k, Channel: "example", Address: owner})
			e.Origin = "example:7"
			if seq := appendEvent(t, j, e); seq != 7 {
				t.Fatalf("the input is event %d, want 7", seq)
			}
			a := newAgent(t, Parts{Journal: j, Identity: paired(t), Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})

			err := a.Start(context.Background())

			if want := fmt.Sprintf("event 7: unknown input kind %q", k); err == nil || err.Error() != want {
				t.Fatalf("Start returned %v, want %s", err, want)
			}
		})
	}
}
