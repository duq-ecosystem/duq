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
		if e.Type == string(inputReceived) && e.Origin == versionOrigin+version.Name {
			var d inputData
			if err := json.Unmarshal(e.Data, &d); err != nil {
				t.Fatal(err)
			}
			inputs = append(inputs, d)
		}
	}
	return asked, inputs, err
}

// Pipeline: The start puts the input of its version.
// Pipeline: The input names the default channel among the owner's accounts.
// Pipeline: The first start greets with the version.
func TestPipelineTheGreetingIsAnInputLikeAnyOther(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j, ch, eng := journaltest.New(), channeltest.New("example"), enginetest.New(enginetest.Answer("ok"))
		p := parts(t, ch.Approvals())
		p.Journal, p.Engine, p.Identity = j, eng, paired(t, "other", "example")

		asked, inputs, err := greetOn(t, p, current)

		if err != nil || len(inputs) != 1 || !slices.Equal(asked, []string{""}) {
			t.Fatalf("Run() = %v with the inputs %+v, the notes asked since %q; want nil, the one input, asked since no version", err, inputs, asked)
		}
		if d := inputs[0]; d.Kind != kindVersion || d.Channel != "example" || d.Address != owner || d.User != "owner" ||
			!strings.Contains(d.Message.Text(), "1.2.3.4") || !strings.Contains(d.Message.Text(), "Reads voice messages.") {
			t.Errorf("the input is %+v; want the version and its notes to the owner in example", d)
		}
		if got := data[noData](t, j, ownerGreeted); len(got) != 0 {
			t.Errorf("the journal holds %s; want no %s", got, ownerGreeted)
		}
		if calls := eng.Requests(); len(calls) != 1 || lastSeen(t, eng) != inputs[0].Message.Text() {
			t.Errorf("the engine was asked %+v; want once with the text of the input last", calls)
		}
		if got, want := ch.Calls(), []string{"send 4242: ok"}; !slices.Equal(got, want) {
			t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
		}
	})
}

func TestPipelineTheLastGreetedVersionIsReadFromTheJournalAfterARestart(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		before func(t *testing.T, j journal.Journal)
		asked  []string
	}{
		{
			// Pipeline: A second start on the same version appends nothing.
			name: "a_second_start_on_the_same_version_appends_nothing",
			before: func(t *testing.T, j journal.Journal) {
				t.Helper()
				greet(t, j, current.Name)
			},
		},
		{
			name: "the_notes_are_asked_since_the_last_version_greeted",
			before: func(t *testing.T, j journal.Journal) {
				t.Helper()
				greet(t, j, "1.1.0.0")
				greet(t, j, "1.0.0.0")
			},
			asked: []string{"1.0.0.0"},
		},
		{
			// Pipeline: The greeted version is read by the kind.
			name: "the_greeted_version_is_read_by_the_kind",
			before: func(t *testing.T, j journal.Journal) {
				t.Helper()
				answered(t, j, "version:9.9.9.9", "notice", "ok", "")
			},
			asked: []string{""},
		},
		{
			// Pipeline: A journal with owner.greeted starts.
			name: "a_journal_with_owner.greeted_starts",
			before: func(t *testing.T, j journal.Journal) {
				t.Helper()
				add(t, j, mustEvent[map[string]string](t, 0, ownerGreeted, map[string]string{"channel": "example"}))
			},
			asked: []string{""},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				j := journaltest.New()
				c.before(t, j)

				if asked, inputs, err := greetOn(t, pairedIn(t, j, "example"), current); err != nil || !slices.Equal(asked, c.asked) || len(inputs) != 1 {
					t.Errorf("Run() = %v with the notes asked since %q and the inputs %+v; want nil, one input, asked since %q", err, asked, inputs, c.asked)
				}
			})
		})
	}
}

func TestTheTextHoldsEveryNoteUnderItsVersion(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		version := Version{Name: "1.2.0.0", Notes: func(string) ([]Note, error) {
			return []Note{{Version: "1.1.0.0", Text: "b"}, {Version: "1.2.0.0", Text: "c"}}, nil
		}}

		_, inputs, err := greetOn(t, pairedIn(t, journaltest.New(), "example"), version)

		if err != nil || len(inputs) != 1 || !strings.HasSuffix(inputs[0].Message.Text(), "Version 1.1.0.0:\nb\n\nVersion 1.2.0.0:\nc\n") {
			t.Errorf("Run() = %v with the inputs %+v; want nil and the notes of 1.1.0.0 and then 1.2.0.0, each under its version", err, inputs)
		}
	})
}

func TestPipelineNotesThatCannotBeReadStopTheCore(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := journaltest.New()
		failure := errors.New("version 1.2.3.4 has no notes")
		version := Version{Name: "1.2.3.4", Notes: func(string) ([]Note, error) { return nil, failure }}

		_, _, err := greetOn(t, pairedIn(t, j, "example"), version)

		if !errors.Is(err, failure) || len(read(t, j)) != 0 {
			t.Errorf("Run() = %v and the journal holds %d events; want %v and nothing", err, len(read(t, j)), failure)
		}
	})
}

func TestPipelineAStartOnAGreetedVersionAsksTheJournalForNothing(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		_, p := example(t)
		greet(t, p.Journal, "9.9.9.9")
		j := &appendsJournal{Journal: p.Journal}
		p.Journal = j
		asked, _, err := greetOn(t, p, current)
		if err != nil {
			t.Fatalf("Run() = %v; want nil", err)
		}
		if got := j.Appends(); len(got) != 0 || len(asked) != 0 {
			t.Errorf("a start on the greeted version %s appended %v and asked the notes since %q; want no append and no notes", current.Name, got, asked)
		}
	})
}

func TestPipelineAMessageAndAVersionAreRecordedWithTheirKinds(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, ch.Approvals())
		p.Journal = journaltest.New()

		serve(t, p, ch, message("7", "hello"))

		var got []string
		for _, e := range read(t, p.Journal) {
			if e.Type != string(inputReceived) {
				continue
			}
			var d inputData
			if err := json.Unmarshal(e.Data, &d); err != nil {
				t.Fatal(err)
			}
			got = append(got, string(d.Kind)+" "+e.Origin)
		}
		if want := []string{string(kindVersion) + " version:1.2.3.4", string(kindMessage) + " example:7"}; !slices.Equal(got, want) {
			t.Errorf("input.received kinds and origins = %q; want %q", got, want)
		}
	})
}
