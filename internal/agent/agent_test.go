package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	"github.com/duq-ecosystem/duq/internal/command"
	"github.com/duq-ecosystem/duq/internal/command/commandtest"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

// owner is the identifier and the address of the owner in every channel of these tests.
const owner = "4242"

// greeting is the seq of the last event of the greeting of the version current in the journal of parts.
const greeting = 3

// errUnreachable is the failure of a channel that cannot reach its platform.
var errUnreachable = errors.New("no route to the platform")

// current is the version of the agents of these tests.
var current = Version{Name: "1.2.3.4", Notes: func(string) ([]Note, error) {
	return []Note{{Version: "1.2.3.4", Text: "Reads voice messages."}}, nil
}}

// parts returns the parts of an agent whose one channel, the default one, is ch, whose owner is paired in it, whose
// engine answers ok, and whose journal holds the greeting of the version current.
func parts(t *testing.T, ch channel.Channel) Parts {
	t.Helper()
	j := journaltest.New()
	greet(t, j, current.Name)
	return Parts{
		Log: slog.New(slog.DiscardHandler), Engine: enginetest.New(enginetest.Answer("ok")),
		Gate: approval.NewGate(toolstest.New()), Tools: func(p tools.Provider) tools.Provider { return p },
		Journal: j, Identity: paired(t, ch.Name()), Limits: Limits{Tokens: 100}, Version: current,
		DefaultChannel: ch.Name(), Channels: []channel.Channel{ch},
	}
}

// greet appends the greeting of the version, which left nothing in the context, to the journal.
func greet(t *testing.T, j journal.Journal, version string) {
	t.Helper()
	seq := add(t, j, input(t, versionOrigin+version, inputData{Kind: kindVersion, Channel: "example", Address: owner}))
	add(t, j, mustEvent(t, seq, turnFinished, finishedData{}))
	add(t, j, mustEvent(t, seq, answerWithheld, struct{}{}))
}

// paired returns an identity whose owner has an account in each of the channels.
func paired(t *testing.T, channels ...string) identity.Identity {
	t.Helper()
	ids := identitytest.New()
	for _, name := range channels {
		if err := ids.PairOwner(t.Context(), identity.Account{Channel: name, ExternalID: owner, Address: owner}); err != nil {
			t.Fatal(err)
		}
	}
	return ids
}

// started returns the agent of the parts after its start.
func started(t *testing.T, p Parts) *Agent {
	t.Helper()
	a, err := New(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	return a
}

// running starts the agent of the parts and runs it in the bubble of the test until everything waits; stop ends the
// run and returns what Run returned.
func running(t *testing.T, p Parts) (stop func() error) {
	t.Helper()
	a := started(t, p)
	ctx, cancel := context.WithCancel(t.Context())
	ran := make(chan error, 1)
	go func() { ran <- a.Run(ctx) }()
	synctest.Wait()
	return func() error {
		cancel()
		return <-ran
	}
}

// say hands the message m to the channel and waits until the agent has done what it does with it.
func say(t *testing.T, ch *channeltest.Channel, m channel.Inbound) {
	t.Helper()
	if err := ch.Hand(m); err != nil {
		t.Fatal(err)
	}
	synctest.Wait()
}

// message is the message id of the owner with the text.
func message(id, text string) channel.Inbound {
	return channel.Inbound{ID: id, Sender: owner, Address: owner, Text: text}
}

// input returns the input.received of the origin with the data.
func input(t *testing.T, origin string, data inputData) journal.Event {
	t.Helper()
	e := mustEvent(t, 0, inputReceived, data)
	e.Origin = origin
	return e
}

// mustEvent returns the event of the turn with the data.
func mustEvent(t *testing.T, turn int64, eventType string, data any) journal.Event {
	t.Helper()
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	return journal.Event{Turn: turn, Type: eventType, Data: raw}
}

// stored returns the event of the turn whose data is the JSON as it is stored.
func stored(turn int64, eventType, data string) journal.Event {
	return journal.Event{Turn: turn, Type: eventType, Data: json.RawMessage(data)}
}

// add appends the event and returns its seq.
func add(t *testing.T, j journal.Journal, e journal.Event) int64 {
	t.Helper()
	if err := j.Append(t.Context(), e); err != nil {
		t.Fatal(err)
	}
	events := read(t, j)
	return events[len(events)-1].Seq
}

// answered appends the delivered turn of the input with the origin and the text whose model answered the answer in
// the session.
func answered(t *testing.T, j journal.Journal, k kind, origin, text, answer, session string) {
	t.Helper()
	seq := add(t, j, input(t, origin, inputData{
		Kind: k, Channel: "example", Address: owner, Message: dialog.TextMessage(dialog.User, text),
	}))
	add(t, j, mustEvent(t, seq, turnStarted, struct{}{}))
	add(t, j, mustEvent(t, seq, modelReplied, repliedData{Message: dialog.TextMessage(dialog.Assistant, answer), Session: session}))
	add(t, j, mustEvent(t, seq, turnFinished, finishedData{}))
	add(t, j, mustEvent(t, seq, answerDelivered, struct{}{}))
}

// read returns the events of the journal.
func read(t *testing.T, j journal.Journal) []journal.Event {
	t.Helper()
	events, err := j.Read(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	return events
}

// typesAfter returns the types of the events of the journal after the seq, in order.
func typesAfter(t *testing.T, j journal.Journal, seq int64) []string {
	t.Helper()
	var out []string
	for _, e := range read(t, j) {
		if e.Seq > seq {
			out = append(out, e.Type)
		}
	}
	return out
}

// data returns the data of the events of the type, as stored, in order.
func data(t *testing.T, j journal.Journal, eventType string) []string {
	t.Helper()
	var out []string
	for _, e := range read(t, j) {
		if e.Type == eventType {
			out = append(out, string(e.Data))
		}
	}
	return out
}

// lastSeen returns the text of the last message of the last call of the engine.
func lastSeen(eng *enginetest.Engine) string {
	requests := eng.Requests()
	messages := requests[len(requests)-1].Messages
	return messages[len(messages)-1].Text()
}

func TestNewRefusesAnAbsentPart(t *testing.T) {
	t.Parallel()
	for name, absent := range map[string]func(*Parts){
		"Log": func(p *Parts) { p.Log = nil }, "Engine": func(p *Parts) { p.Engine = nil },
		"Gate": func(p *Parts) { p.Gate = nil }, "Tools": func(p *Parts) { p.Tools = nil },
		"Journal": func(p *Parts) { p.Journal = nil }, "Identity": func(p *Parts) { p.Identity = nil },
		"Version.Notes": func(p *Parts) { p.Version.Notes = nil },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := parts(t, channeltest.New("example").Approvals())
			absent(&p)

			if a, err := New(p); a != nil || err == nil || err.Error() != "agent: no "+name {
				t.Fatalf("New returned %v, %v; want no agent and the error agent: no %s", a, err, name)
			}
		})
	}
}

func TestNewRefusesADefaultChannelThatIsNotOneOfItsChannels(t *testing.T) {
	t.Parallel()
	p := parts(t, channeltest.New("example").Approvals())
	p.DefaultChannel = "signal"

	if a, err := New(p); a != nil || err == nil || !strings.Contains(err.Error(), `"signal"`) {
		t.Fatalf("New returned %v, %v; want no agent and an error that names the channel signal", a, err)
	}
}

func TestPipelineNewRefusesADefaultChannelThatCannotShowApprovals(t *testing.T) {
	t.Parallel()
	p := parts(t, channeltest.New("plain").Plain())

	if a, err := New(p); a != nil || err == nil || err.Error() != `agent: the default channel "plain" does not support approvals` {
		t.Fatalf("New returned %v, %v; want no agent and the error that the default channel plain does not support approvals", a, err)
	}
}

func TestNewRefusesTwoCommandsOfOneName(t *testing.T) {
	t.Parallel()
	p := parts(t, channeltest.New("example").Approvals())
	p.Commands = []command.Command{commandtest.New("probe", command.Reply{}, nil), commandtest.New("probe", command.Reply{}, nil)}

	if a, err := New(p); a != nil || err == nil || !strings.Contains(err.Error(), `"probe"`) {
		t.Fatalf("New returned %v, %v; want no agent and an error that names probe", a, err)
	}
}

func TestNewRefusesTwoChannelsOfOneName(t *testing.T) {
	t.Parallel()
	p := parts(t, channeltest.New("example").Approvals())
	p.Channels = append(p.Channels, channeltest.New("example").Plain())

	if a, err := New(p); a != nil || err == nil || err.Error() != `agent: two channels named "example"` {
		t.Fatalf("New returned %v, %v; want no agent and the error that two channels are named example", a, err)
	}
}

func TestAStartWithoutTheOwnerFailsAndKeepsNothing(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name     string
		identity identity.Identity
		want     string
	}{
		{"no owner", paired(t), "no owner is paired; run the install command on the server"},
		{"no account in the default channel", paired(t, "other"), "the owner has no account in the default channel example"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			p := parts(t, channeltest.New("example").Approvals())
			p.Identity = c.identity
			a, err := New(p)
			if err != nil {
				t.Fatal(err)
			}

			if err := a.Start(t.Context()); err == nil || err.Error() != c.want {
				t.Fatalf("Start returned %v, want %s", err, c.want)
			}
			if got := typesAfter(t, p.Journal, greeting); len(got) != 0 {
				t.Fatalf("the journal holds %v, want nothing", got)
			}
		})
	}
}

func TestPipelineAnInputOfAnUnknownKindIsRefused(t *testing.T) {
	t.Parallel()
	for _, k := range []kind{"reminder", ""} {
		t.Run(string(k), func(t *testing.T) {
			t.Parallel()
			p := parts(t, channeltest.New("example").Approvals())
			seq := add(t, p.Journal, input(t, "example:7", inputData{Kind: k, Channel: "example", Address: owner}))
			a, err := New(p)
			if err != nil {
				t.Fatal(err)
			}

			if err, want := a.Start(t.Context()), fmt.Sprintf("event %d: unknown input kind %q", seq, k); err == nil || err.Error() != want {
				t.Fatalf("Start returned %v, want %s", err, want)
			}
		})
	}
}

func TestPipelineAMessageHandedToTheChannelIsAnsweredByTheRunningAgent(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, ch.Approvals())
		stop := running(t, p)

		say(t, ch, message("7", "hello"))

		if err := stop(); err != nil {
			t.Fatal(err)
		}
		if got, want := ch.Calls(), []string{"send 4242: ok"}; !slices.Equal(got, want) {
			t.Errorf("the channel was called %q, want %q", got, want)
		}
		want := []string{inputReceived, turnStarted, modelReplied, turnFinished, answerDelivered}
		if got := typesAfter(t, p.Journal, greeting); !slices.Equal(got, want) {
			t.Errorf("the journal holds %v, want %v", got, want)
		}
		if got, want := data(t, p.Journal, modelReplied), []string{
			`{"message":{"role":"assistant","parts":[{"type":"text","content":"ok"}]},"usage":{"input_tokens":1,"output_tokens":1,"cache_read_input_tokens":0},"session":""}`,
		}; !slices.Equal(got, want) {
			t.Errorf("the journal stores the reply as %s, want %s", got, want)
		}
	})
}

func TestPipelineACoreThatIsStoppedDuringATurnRecordsNoFailure(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, ch.Approvals())
		p.Engine = enginetest.New(func(ctx context.Context, _ engine.Request) (engine.Reply, error) {
			<-ctx.Done()
			return engine.Reply{}, ctx.Err()
		})
		stop := running(t, p)
		say(t, ch, message("7", "hello"))

		if err := stop(); err != nil {
			t.Fatalf("Run returned %v, want nothing", err)
		}
		if got, want := typesAfter(t, p.Journal, greeting), []string{inputReceived, turnStarted}; !slices.Equal(got, want) {
			t.Errorf("the journal holds %v, want %v", got, want)
		}
		if got := ch.Calls(); len(got) != 0 {
			t.Errorf("the channel was called %q, want nothing", got)
		}
	})
}

func TestAnAnswerThatCannotBeSentStopsTheCore(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		ch.Fail(errUnreachable)
		p := parts(t, ch.Approvals())
		seq := add(t, p.Journal, input(t, "example:1", inputData{Kind: kindMessage, Channel: "example", Address: owner}))
		add(t, p.Journal, mustEvent(t, seq, turnStarted, struct{}{}))
		add(t, p.Journal, mustEvent(t, seq, modelReplied, repliedData{Message: dialog.TextMessage(dialog.Assistant, "answer")}))
		add(t, p.Journal, mustEvent(t, seq, turnFinished, finishedData{}))

		if err := running(t, p)(); !errors.Is(err, errUnreachable) {
			t.Fatalf("Run returned %v, want the failure of the send", err)
		}
		if got := typesAfter(t, p.Journal, seq); got[len(got)-1] != turnFinished {
			t.Fatalf("the journal holds %v, want it to end with %s", got, turnFinished)
		}
	})
}

func TestASilentAnswerIsWithheldWithoutTheChannel(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		ch.Fail(errUnreachable)
		p := parts(t, ch.Approvals())
		p.Engine = enginetest.New(enginetest.Answer(silence))
		stop := running(t, p)

		say(t, ch, message("7", "ok"))

		if err := stop(); err != nil {
			t.Fatalf("Run returned %v, want nothing sent and no error", err)
		}
		events := read(t, p.Journal)
		if last := events[len(events)-1]; last.Type != answerWithheld || string(last.Data) != "{}" || ch.Calls() != nil {
			t.Fatalf("the journal ends with %s holding %s and the channel was called %q, want %s holding {} and no call", last.Type, last.Data, ch.Calls(), answerWithheld)
		}
	})
}

func TestAStrangerIsSentTheStrangersReplyAndNothingIsKept(t *testing.T) {
	t.Parallel()
	for name, m := range map[string]channel.Inbound{
		"a text":                     {ID: "7", Sender: "41", Address: "41", Text: "hello"},
		"a message without text":     {ID: "7", Sender: "41", Address: "41"},
		"a command of the messenger": {ID: "7", Sender: "41", Address: "41", Text: "/start", Command: "start"},
		"a command of the core":      {ID: "7", Sender: "41", Address: "41", Text: "/probe one", Command: "probe", Words: []string{"one"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ch := channeltest.New("example")
				p := parts(t, ch.Approvals())
				probe := commandtest.New("probe", command.Reply{Text: "probed"}, nil)
				p.Commands = []command.Command{probe}
				stop := running(t, p)

				say(t, ch, m)

				if err := stop(); err != nil {
					t.Fatal(err)
				}
				if got, want := ch.Calls(), []string{"send 41: " + stranger}; !slices.Equal(got, want) {
					t.Errorf("the channel was called %q, want %q", got, want)
				}
				if got := typesAfter(t, p.Journal, greeting); len(got) != 0 || len(probe.Calls()) != 0 {
					t.Errorf("the journal holds %v and the command ran %v, want nothing", got, probe.Calls())
				}
			})
		})
	}
}

func TestAReplyThatCannotBeSentLeavesTheMessageUnconfirmed(t *testing.T) {
	t.Parallel()
	for name, m := range map[string]channel.Inbound{
		"the stranger's reply": {ID: "7", Sender: "41", Address: "41", Text: "hello"},
		"the fixed reply":      {ID: "7", Sender: owner, Address: owner},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ch := channeltest.New("example")
				p := parts(t, ch.Approvals())
				stop := running(t, p)
				ch.Fail(errUnreachable)

				if err := ch.Hand(m); err == nil || !strings.Contains(err.Error(), "send "+name) || !errors.Is(err, errUnreachable) {
					t.Fatalf("the message was confirmed with %v, want the failure of sending %s", err, name)
				}
				if err := stop(); !errors.Is(err, errUnreachable) {
					t.Fatalf("Run returned %v, want the failure of the send", err)
				}
				if got := typesAfter(t, p.Journal, greeting); len(got) != 0 {
					t.Errorf("the journal holds %v, want nothing", got)
				}
			})
		})
	}
}

func TestTheOwnersMessageWithoutTextGetsTheFixedReply(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, ch.Approvals())
		stop := running(t, p)

		say(t, ch, message("7", ""))

		if err := stop(); err != nil {
			t.Fatal(err)
		}
		if got, want := ch.Calls(), []string{"send 4242: " + onlyText}; !slices.Equal(got, want) {
			t.Errorf("the channel was called %q, want %q", got, want)
		}
		if got := typesAfter(t, p.Journal, greeting); len(got) != 0 {
			t.Errorf("the journal holds %v, want nothing", got)
		}
	})
}

func TestTheOwnersMessagesAreKeptWithTheOwnerAndTheirCommand(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, ch.Approvals())
		stop := running(t, p)

		say(t, ch, message("7", "hello"))
		say(t, ch, channel.Inbound{ID: "8", Sender: owner, Address: owner, Text: "/start", Command: "start"})

		if err := stop(); err != nil {
			t.Fatal(err)
		}
		want := []string{
			`{"kind":"message","channel":"example","address":"4242","user":"owner","message":{"role":"user","parts":[{"type":"text","content":"hello"}]}}`,
			`{"kind":"message","channel":"example","address":"4242","user":"owner","command":"start","message":{"role":"user","parts":[{"type":"text","content":"/start"}]}}`,
		}
		if got := data(t, p.Journal, inputReceived)[1:]; !slices.Equal(got, want) {
			t.Fatalf("the journal keeps the inputs %s, want %s", got, want)
		}
	})
}

func TestTheSameMessageHandedTwiceIsRecordedOnce(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, ch.Approvals())
		eng := enginetest.New(enginetest.Answer("ok"))
		p.Engine = eng
		stop := running(t, p)

		say(t, ch, message("7", "hello"))
		say(t, ch, message("7", "hello"))

		if err := stop(); err != nil {
			t.Fatal(err)
		}
		if got := data(t, p.Journal, inputReceived); len(got) != 2 || len(eng.Requests()) != 1 {
			t.Fatalf("the journal holds the inputs %s and the engine ran %d times, want the message once", got, len(eng.Requests()))
		}
	})
}

// failingJournal is a journal in memory whose every append fails once it is failing.
type failingJournal struct {
	journal.Journal
	failing atomic.Bool
}

// errJournal is the error of every append of a failing failingJournal.
var errJournal = errors.New("the journal is unreachable")

func (j *failingJournal) Append(ctx context.Context, events ...journal.Event) error {
	if j.failing.Load() {
		return errJournal
	}
	return j.Journal.Append(ctx, events...)
}

func TestAJournalThatFailsDoesNotConfirmTheMessage(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, ch.Approvals())
		j := &failingJournal{Journal: p.Journal}
		p.Journal = j
		stop := running(t, p)
		j.failing.Store(true)

		if err := ch.Hand(message("7", "hello")); !errors.Is(err, errJournal) {
			t.Fatalf("the message was confirmed with %v, want the journal's error", err)
		}
		if err := stop(); !errors.Is(err, errJournal) {
			t.Fatalf("Run returned %v, want the journal's error", err)
		}
	})
}

func TestAnInputKeptBeforeAStopIsTheNextTurn(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, ch.Approvals())
		add(t, p.Journal, input(t, "example:1", inputData{
			Kind: kindMessage, Channel: "example", Address: owner, Message: dialog.TextMessage(dialog.User, "hello"),
		}))

		if err := running(t, p)(); err != nil {
			t.Fatal(err)
		}
		if got, want := ch.Calls(), []string{"send 4242: ok"}; !slices.Equal(got, want) {
			t.Fatalf("the channel was called %q, want %q", got, want)
		}
	})
}

func TestATurnTheCoreStoppedInIsRunAgainInANewEngineSession(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, ch.Approvals())
		eng := enginetest.New(enginetest.Answer("two"))
		p.Engine = eng
		answered(t, p.Journal, kindMessage, "example:1", "first", "one", "kept")
		seq := add(t, p.Journal, input(t, "example:2", inputData{
			Kind: kindMessage, Channel: "example", Address: owner, Message: dialog.TextMessage(dialog.User, "second"),
		}))
		add(t, p.Journal, mustEvent(t, seq, turnStarted, struct{}{}))

		if err := running(t, p)(); err != nil {
			t.Fatal(err)
		}
		want := []dialog.Message{
			dialog.TextMessage(dialog.User, "first"), dialog.TextMessage(dialog.Assistant, "one"), dialog.TextMessage(dialog.User, "second"),
		}
		if got := eng.Requests(); len(got) != 1 || got[0].Session != "" || !reflect.DeepEqual(got[0].Messages, want) {
			t.Fatalf("the engine was asked %+v, want the turn once in a new session", got)
		}
		if got, want := typesAfter(t, p.Journal, seq+1), []string{modelReplied, turnFinished, answerDelivered}; !slices.Equal(got, want) {
			t.Fatalf("the journal holds %v after the turn's start, want %v", got, want)
		}
	})
}

// appendsJournal is a journal in memory that records the types of the events of each append.
type appendsJournal struct {
	journal.Journal
	mu      sync.Mutex
	appends [][]string
}

func (j *appendsJournal) Append(ctx context.Context, events ...journal.Event) error {
	appended := make([]string, 0, len(events))
	for _, e := range events {
		appended = append(appended, e.Type)
	}
	j.mu.Lock()
	j.appends = append(j.appends, appended)
	j.mu.Unlock()
	return j.Journal.Append(ctx, events...)
}

// Appends returns the types of the events of each append, in order.
func (j *appendsJournal) Appends() [][]string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return slices.Clone(j.appends)
}
