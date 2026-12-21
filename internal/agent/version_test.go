package agent

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
)

// pairedIn returns the parts of an agent on the channel example with the journal, whose owner has an account in each
// of the channels.
func pairedIn(t *testing.T, j journal.Journal, channels ...string) Parts {
	t.Helper()
	p := parts(t, channeltest.New("example").Approvals())
	p.Journal, p.Identity = j, paired(t, channels...)
	return p
}

// greetOn runs the agent of the parts on the version, and returns the versions the notes were asked since, the inputs
// of the version kept in the journal of the parts, and what Run returned.
func greetOn(t *testing.T, p Parts, version Version) (asked []string, inputs []inputData, err error) {
	t.Helper()
	notes := version.Notes
	p.Version = Version{Name: version.Name, Notes: func(last string) ([]Note, error) {
		asked = append(asked, last)
		return notes(last)
	}}
	err = running(t, p)()
	for _, e := range read(t, p.Journal) {
		if e.Type == inputReceived && e.Origin == versionOrigin+version.Name {
			var d inputData
			if err := json.Unmarshal(e.Data, &d); err != nil {
				t.Fatal(err)
			}
			inputs = append(inputs, d)
		}
	}
	return asked, inputs, err
}

// notesOf returns the version whose notes are the note alone.
func notesOf(name, note string) Version {
	return Version{Name: name, Notes: func(string) ([]Note, error) { return []Note{{Version: name, Text: note}}, nil }}
}

func TestTheStartPutsTheInputOfItsVersion(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j, ch, eng := journaltest.New(), channeltest.New("example"), enginetest.New(enginetest.Answer("ok"))
		p := parts(t, ch.Approvals())
		p.Journal, p.Engine = j, eng

		asked, inputs, err := greetOn(t, p, current)

		if err != nil || len(inputs) != 1 || !slices.Equal(asked, []string{""}) {
			t.Fatalf("the run returned %v with the inputs %+v, the notes asked since %q; want the one input, asked since no version", err, inputs, asked)
		}
		if d := inputs[0]; d.Kind != kindVersion || d.Channel != "example" || d.Address != owner || d.User != "owner" ||
			!strings.Contains(d.Message.Text(), "1.2.3.4") || !strings.Contains(d.Message.Text(), "Reads voice messages.") {
			t.Fatalf("the input is %+v, want the version and its notes to the owner in example", d)
		}
		if got := data(t, j, ownerGreeted); len(got) != 0 {
			t.Fatalf("the journal holds %s, want no %s", got, ownerGreeted)
		}
		if calls := eng.Requests(); len(calls) != 1 || lastSeen(eng) != inputs[0].Message.Text() {
			t.Fatalf("the engine was called %d times, want once with the text of the input last", len(calls))
		}
		if got, want := ch.Calls(), []string{"send 4242: ok"}; !slices.Equal(got, want) {
			t.Fatalf("the channel was called %q, want %q", got, want)
		}
	})
}

func TestASecondStartOnTheSameVersionAppendsNothing(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := journaltest.New()
		greet(t, j, current.Name)

		if _, inputs, err := greetOn(t, pairedIn(t, j, "example"), current); err != nil || len(inputs) != 1 {
			t.Fatalf("the run returned %v with the inputs %+v, want the one of the earlier start", err, inputs)
		}
	})
}

func TestTheNotesAreAskedSinceTheLastVersionGreeted(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := journaltest.New()
		greet(t, j, "1.1.0.0")
		greet(t, j, "1.0.0.0")

		if asked, _, err := greetOn(t, pairedIn(t, j, "example"), notesOf("1.2.0.0", "n")); err != nil || !slices.Equal(asked, []string{"1.0.0.0"}) {
			t.Fatalf("the run returned %v with the notes asked since %q, want since 1.0.0.0, the latest greeted", err, asked)
		}
	})
}

func TestTheGreetedVersionIsReadByTheKind(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := journaltest.New()
		answered(t, j, kindMessage, "version:9.9.9.9", "notice", "ok", "")

		if asked, inputs, err := greetOn(t, pairedIn(t, j, "example"), current); err != nil || !slices.Equal(asked, []string{""}) || len(inputs) != 1 {
			t.Fatalf("the run returned %v with the notes asked since %q and the inputs %+v, want one input asked since no version", err, asked, inputs)
		}
	})
}

func TestTheTextHoldsEveryNoteUnderItsVersion(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		version := Version{Name: "1.2.0.0", Notes: func(string) ([]Note, error) {
			return []Note{{Version: "1.1.0.0", Text: "b"}, {Version: "1.2.0.0", Text: "c"}}, nil
		}}

		_, inputs, err := greetOn(t, pairedIn(t, journaltest.New(), "example"), version)

		if err != nil || len(inputs) != 1 || !strings.HasSuffix(inputs[0].Message.Text(), "Version 1.1.0.0:\nb\n\nVersion 1.2.0.0:\nc\n") {
			t.Fatalf("the run returned %v with the inputs %+v, want the notes of 1.1.0.0 and then 1.2.0.0, each under its version", err, inputs)
		}
	})
}

func TestTheInputNamesTheDefaultChannelAmongTheOwnersAccounts(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		_, inputs, err := greetOn(t, pairedIn(t, journaltest.New(), "other", "example"), current)

		if err != nil || len(inputs) != 1 || inputs[0].Channel != "example" {
			t.Fatalf("the run returned %v with the inputs %+v, want the one input in example", err, inputs)
		}
	})
}

func TestAJournalWithOwnerGreetedStarts(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := journaltest.New()
		add(t, j, mustEvent(t, 0, ownerGreeted, map[string]string{"channel": "example"}))

		if _, inputs, err := greetOn(t, pairedIn(t, j, "example"), current); err != nil || len(inputs) != 1 {
			t.Fatalf("the run returned %v with the inputs %+v, want the input of the version", err, inputs)
		}
	})
}

func TestNotesThatCannotBeReadStopTheCore(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := journaltest.New()
		version := Version{Name: "1.2.3.4", Notes: func(string) ([]Note, error) { return nil, errors.New("version 1.2.3.4 has no notes") }}

		_, _, err := greetOn(t, pairedIn(t, j, "example"), version)

		if err == nil || !strings.Contains(err.Error(), "version 1.2.3.4 has no notes") || len(read(t, j)) != 0 {
			t.Fatalf("the run returned %v and the journal holds %d events, want the error of the notes and nothing", err, len(read(t, j)))
		}
	})
}
