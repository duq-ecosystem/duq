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

// engineName is the name of the engine of the agents of these tests.
const engineName = "example"

// greeting is the seq of the last event of the greeting of the version current in the journal of parts.
const greeting = 3

// errUnreachable is the failure of a channel that cannot reach its platform: what it sends does not arrive.
var errUnreachable = errors.New("no route to the platform")

// errNoChat is the failure of a channel whose platform refuses a message for good.
var errNoChat = fmt.Errorf("%w: no such chat", channel.ErrRefused)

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
		Log: slog.New(slog.DiscardHandler), Engine: enginetest.New(enginetest.Answer("ok")), EngineName: engineName,
		Gate: approval.NewGate(toolstest.New()), Tools: func(s tools.Source) tools.Provider { return tools.ProviderFunc(s.List) },
		Journal: j, Identity: paired(t, ch.Name()), Fits: func(engine.Request) bool { return true }, Version: current,
		DefaultChannel: ch.Name(), Channels: []channel.Channel{ch},
	}
}

// example returns a channel example with approvals and the parts of an agent whose one channel it is.
func example(t *testing.T) (*channeltest.Channel, Parts) {
	t.Helper()
	ch := channeltest.New("example")
	return ch, parts(t, ch.Approvals())
}

// greet appends the greeting of the version, which left nothing in the context, to the journal.
func greet(t *testing.T, j journal.Journal, version string) {
	t.Helper()
	seq := add(t, j, input(t, versionOrigin+version, inputData{Kind: kindVersion, Channel: "example", Address: owner}))
	add(t, j, mustEvent(t, seq, turnFinished, finishedData{}))
	add(t, j, mustEvent(t, seq, answerWithheld, noData{}))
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

// serve runs the agent of the parts, hands the channel the messages one after the other, each once the agent has done
// what it does with the one before, and stops the agent, whose run must end without an error.
func serve(t *testing.T, p Parts, ch *channeltest.Channel, messages ...channel.Inbound) {
	t.Helper()
	stop := running(t, p)
	for _, m := range messages {
		say(t, ch, m)
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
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
func mustEvent[T any](t *testing.T, turn int64, eventType event[T], data T) journal.Event {
	t.Helper()
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	return journal.Event{Turn: turn, Type: string(eventType), Data: raw}
}

// stored returns the event of the turn whose data is the JSON as it is stored.
func stored[T any](turn int64, eventType event[T], data string) journal.Event {
	return journal.Event{Turn: turn, Type: string(eventType), Data: json.RawMessage(data)}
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
// the session, and returns the seq of its input.
func answered(t *testing.T, j journal.Journal, origin, text, answer, session string) int64 {
	t.Helper()
	seq := add(t, j, input(t, origin, inputData{
		Kind: kindMessage, Channel: "example", Address: owner, Message: dialog.TextMessage(dialog.User, text),
	}))
	add(t, j, mustEvent(t, seq, turnStarted, noData{}))
	add(t, j, mustEvent(t, seq, modelReplied, repliedData{Message: dialog.TextMessage(dialog.Assistant, answer), Session: session, Engine: engineName}))
	add(t, j, mustEvent(t, seq, turnFinished, finishedData{}))
	add(t, j, mustEvent(t, seq, answerDelivered, noData{}))
	return seq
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
func data[T any](t *testing.T, j journal.Journal, eventType event[T]) []string {
	t.Helper()
	var out []string
	for _, e := range read(t, j) {
		if e.Type == string(eventType) {
			out = append(out, string(e.Data))
		}
	}
	return out
}

// lastSeen returns the text of the last message of the last call of the engine, and fails the test when there is none.
func lastSeen(t *testing.T, eng *enginetest.Engine) string {
	t.Helper()
	requests := eng.Requests()
	if len(requests) == 0 || len(requests[len(requests)-1].Messages) == 0 {
		t.Fatalf("Requests() of the engine = %+v; want a last call with a message", requests)
	}
	messages := requests[len(requests)-1].Messages
	return messages[len(messages)-1].Text()
}

// seenLast returns the texts of the last n messages the engine was given in its last call.
func seenLast(t *testing.T, eng *enginetest.Engine, n int) []string {
	t.Helper()
	requests := eng.Requests()
	if len(requests) == 0 || len(requests[len(requests)-1].Messages) < n {
		t.Fatalf("Requests() of the engine = %+v; want a last call with %d messages", requests, n)
	}
	messages := requests[len(requests)-1].Messages
	texts := make([]string, 0, n)
	for _, m := range messages[len(messages)-n:] {
		if m.Role != dialog.User {
			t.Fatalf("the engine was given %+v among its last %d messages; want user messages", m, n)
		}
		texts = append(texts, m.Text())
	}
	return texts
}

// Pipeline: The agent is not built without a required part.
// Pipeline: An agent without the name of its engine is refused.
// Pipeline: The agent is not built without its gate.
// Pipeline: The application is not built without the wrapping of a turn's tools.
func TestNewRefusesAnAbsentPart(t *testing.T) {
	t.Parallel()
	for name, absent := range map[string]func(*Parts){
		"Log": func(p *Parts) { p.Log = nil }, "Engine": func(p *Parts) { p.Engine = nil },
		"Gate": func(p *Parts) { p.Gate = nil }, "Tools": func(p *Parts) { p.Tools = nil },
		"Journal": func(p *Parts) { p.Journal = nil }, "Identity": func(p *Parts) { p.Identity = nil },
		"Version.Notes": func(p *Parts) { p.Version.Notes = nil }, "EngineName": func(p *Parts) { p.EngineName = "" },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := parts(t, channeltest.New("example").Approvals())
			absent(&p)

			if a, err := New(p); a != nil || err == nil || err.Error() != "agent: no "+name {
				t.Errorf("New() without %s = %v, %v; want nil and the error agent: no %s", name, a, err, name)
			}
		})
	}
}

func TestNewRefusesWhatTheAgentCannotRunOn(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, want string
		change     func(*Parts)
	}{
		{
			name:   "a_default_channel_that_is_not_one_of_its_channels",
			want:   `agent: the default channel "signal" is not one of its channels`,
			change: func(p *Parts) { p.DefaultChannel = "signal" },
		},
		{
			// Pipeline: New refuses a default channel that cannot show approvals.
			name: "Pipeline_An_agent_is_not_built_on_a_default_channel_without_approvals",
			want: "agent: the default channel plain does not support approvals",
			change: func(p *Parts) {
				p.DefaultChannel, p.Channels = "plain", []channel.Channel{channeltest.New("plain").Plain()}
			},
		},
		{
			name: "Pipeline_Two_channels_of_one_name_are_refused",
			want: `agent: two channels named "example"`,
			change: func(p *Parts) {
				p.Channels = append(p.Channels, channeltest.New("example").Approvals())
			},
		},
		{
			name: "Pipeline_Two_commands_of_one_name_are_refused",
			want: `agent: two commands named "probe"`,
			change: func(p *Parts) {
				p.Commands = []command.Command{commandtest.New("probe", command.Reply{}, nil), commandtest.New("probe", command.Reply{}, nil)}
			},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			p := parts(t, channeltest.New("example").Approvals())
			c.change(&p)

			if a, err := New(p); a != nil || err == nil || err.Error() != c.want {
				t.Errorf("New() = %v, %v; want nil and the error %s", a, err, c.want)
			}
		})
	}
}

// Pipeline: Core without an owner does not start.
func TestAStartWithoutTheOwnerFailsAndKeepsNothing(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name     string
		identity identity.Identity
		want     string
	}{
		{
			name:     "Pipeline_A_core_without_an_owner_does_not_start",
			identity: paired(t),
			want:     "no owner is paired; run the install command on the server",
		},
		{
			// Pipeline: A default channel without an account stops the start.
			name:     "no_account_in_the_default_channel",
			identity: paired(t, "other"),
			want:     "the owner has no account in the default channel example",
		},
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
				t.Errorf("Start() = %v; want %s", err, c.want)
			}
			if got := typesAfter(t, p.Journal, greeting); len(got) != 0 {
				t.Errorf("after Start() the journal holds %v; want nothing", got)
			}
		})
	}
}

// Pipeline: An input of an unknown kind stops the start.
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
				t.Errorf("Start() = %v; want %s", err, want)
			}
		})
	}
}

// Pipeline: A repeated origin is kept once by the ledger.
// Pipeline: A command the core does not own enters the journal.
// Pipeline: The data of a message's input holds its keys.
// Pipeline: The input of the owner names the owner.
// Pipeline: An ordinary message leaves no fault.noted and no failure origin.
func TestPipelineAMessageHandedToTheChannelIsAnsweredByTheRunningAgent(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		eng, engineCommand := enginetest.New(enginetest.Answer("ok")), commandtest.New("engine", command.Reply{}, nil)
		p.Engine, p.Commands = eng, []command.Command{engineCommand}
		start := channel.Inbound{ID: "8", Sender: owner, Address: owner, Text: "/start", Command: "start"}

		serve(t, p, ch, message("7", "hello"), message("7", "hello"), start)

		if got, want := ch.Calls(), []string{"send 4242: ok", "send 4242: ok"}; !slices.Equal(got, want) {
			t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
		}
		if requests := eng.Requests(); len(requests) != 2 || requests[0].Watch != nil || len(engineCommand.Calls()) != 0 {
			t.Errorf("the engine was asked %+v and the command engine called %+v; want two requests, the first without a watcher, and no command",
				requests, engineCommand.Calls())
		}
		turn := []string{string(inputReceived), string(turnStarted), string(modelReplied), string(turnFinished), string(answerDelivered)}
		if got, want := typesAfter(t, p.Journal, greeting), slices.Concat(turn, turn); !slices.Equal(got, want) {
			t.Errorf("the journal holds %v; want %v", got, want)
		}
		reply := `{"message":{"role":"assistant","parts":[{"type":"text","content":"ok"}]},"usage":{"input_tokens":1,"output_tokens":1,"cache_read_input_tokens":0},"session":"","engine":"example","level":"default","modality":"text"}`
		if got := data(t, p.Journal, modelReplied); !slices.Equal(got, []string{reply, reply}) {
			t.Errorf("the journal stores the replies as %s; want %s twice", got, reply)
		}
		want := []string{
			`{"kind":"message","channel":"example","address":"4242","user":"owner","modality":"text","message":{"role":"user","parts":[{"type":"text","content":"hello"}]}}`,
			`{"kind":"message","channel":"example","address":"4242","user":"owner","modality":"text","command":"start","message":{"role":"user","parts":[{"type":"text","content":"/start"}]}}`,
		}
		if got := data(t, p.Journal, inputReceived)[1:]; !slices.Equal(got, want) {
			t.Errorf("the journal keeps the inputs %s; want each once with the owner and its command %s", got, want)
		}
	})
}

// Pipeline: A stop during a model call leaves the turn open.
func TestPipelineACoreThatIsStoppedDuringATurnRecordsNoFailure(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		p.Engine = enginetest.New(func(ctx context.Context, _ engine.Request) (engine.Reply, error) {
			<-ctx.Done()
			return engine.Reply{}, ctx.Err()
		})
		stop := running(t, p)
		say(t, ch, message("7", "hello"))

		if err := stop(); err != nil {
			t.Errorf("Run() stopped during a turn = %v; want nil", err)
		}
		if got, want := typesAfter(t, p.Journal, greeting), []string{string(inputReceived), string(turnStarted)}; !slices.Equal(got, want) {
			t.Errorf("the journal holds %v; want %v", got, want)
		}
		if got := ch.Calls(); len(got) != 0 {
			t.Errorf("the channel %s was called %q; want no call", ch.Name(), got)
		}
	})
}

// answerEnds returns the events of the turn of the owner's first message after the greeting that follow its
// turn.finished, each with its data: what the send of its outcome left.
func answerEnds(t *testing.T, j journal.Journal) []string {
	t.Helper()
	one := read(t, j)[greeting].Seq
	var ends []string
	finished := false
	for _, e := range read(t, j) {
		switch {
		case e.Turn != one:
		case finished:
			ends = append(ends, e.Type+" "+string(e.Data))
		default:
			finished = e.Type == string(turnFinished)
		}
	}
	return ends
}

// sendFailedNotice is the notice of a send that did not arrive after parts messages of the answer, with the error.
func sendFailedNotice(parts int, cause string) string {
	return fmt.Sprintf("[send failed: %d of the messages of the answer above, or of the text sent instead of one, reached the owner; the next did not arrive and may or may not have been posted: %q]", parts, cause)
}

// sendRefusedNotice is the notice of a send refused for good after parts messages of the answer, with the error.
func sendRefusedNotice(parts int, cause string) string {
	return fmt.Sprintf("[send failed: %d of the messages of the answer above, or of the text sent instead of one, reached the owner; the platform refused the next for good: %q]", parts, cause)
}

// inSession returns the engine that answers a message with "after " and the text of the last message it is given, in
// the session s1.
func inSession() *enginetest.Engine {
	return enginetest.New(func(_ context.Context, req engine.Request) (engine.Reply, error) {
		return engine.Reply{Message: assistant("after " + req.Messages[len(req.Messages)-1].Text()), Session: "s1"}, nil
	})
}

func TestPipelineAnAnswerThatDidNotArriveClosesItsTurnAndIsToldAtTheNextCall(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		eng := inSession()
		p.Engine = eng
		stop := running(t, p)
		ch.Fail(errors.New("E"))
		say(t, ch, message("one", "one"))

		// The failed send of one starts a failure turn immediately; its send also fails while ch is down, then it waits.
		if got, want := answerEnds(t, p.Journal), []string{`send.failed {"error":"E"}`}; !slices.Equal(got, want) || len(eng.Requests()) != 2 || len(data(t, p.Journal, sendFailed)) != 2 {
			t.Errorf("after one: turn ends %q, send.failed %q, engine calls %d; want %q, 2 send.failed and 2 calls", got, data(t, p.Journal, sendFailed), len(eng.Requests()), want)
		}
		ch.Fail(nil)
		say(t, ch, message("two", "two"))

		if err := stop(); err != nil {
			t.Errorf("Run() = %v; want nil", err)
		}
		got := eng.Requests()
		if len(got) != 3 || got[1].Session != "s1" || got[2].Session != "s1" {
			t.Fatalf("the engine was asked %+v; want 3 requests in session s1", got)
		}
		wantSecond := []dialog.Message{user("[channel: example, modality: text]\none"), assistant("after [channel: example, modality: text]\none"), user(sendFailedNotice(0, "E")), user("[notice]\n" + failureWakeText)}
		if !reflect.DeepEqual(got[1].Messages, wantSecond) {
			t.Errorf("second request messages = %v; want %v", got[1].Messages, wantSecond)
		}
		if last := got[2].Messages; len(last) < 2 || last[len(last)-2].Text() != sendFailedNotice(0, "E") || last[len(last)-1].Text() != "[channel: example, modality: text]\ntwo" {
			t.Errorf("third request tail = %v; want sendFailedNotice then two", last)
		}
		if gotCalls, wantCalls := ch.Calls(), []string{"send 4242: after [channel: example, modality: text]\none", "send 4242: after [notice]\n" + failureWakeText, "send 4242: after [channel: example, modality: text]\ntwo"}; !slices.Equal(gotCalls, wantCalls) {
			t.Errorf("the channel %s was called %q; want %q", ch.Name(), gotCalls, wantCalls)
		}
	})
}

// Pipeline: An error that is not the stop is the error of Run after the stop too.
func TestPipelineAnErrorThatIsNotTheStopIsTheErrorOfRunAfterTheStopToo(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		j := &failingJournal{Journal: p.Journal}
		p.Journal = j
		p.Engine = enginetest.New(func(ctx context.Context, _ engine.Request) (engine.Reply, error) {
			<-ctx.Done()
			j.failing.Store(true)
			return engine.Reply{}, ctx.Err()
		})
		stop := running(t, p)
		say(t, ch, message("7", "hello"))

		if err := stop(); !errors.Is(err, errJournal) {
			t.Errorf("Run() stopped while its journal fails = %v; want %v", err, errJournal)
		}
	})
}

type gatedSend struct {
	cards
	text    string
	sending chan struct{}
	release chan struct{}
	err     error
}

func (g *gatedSend) Send(ctx context.Context, address, text string, part int) (bool, error) {
	if text == g.text {
		close(g.sending)
		<-g.release
		return false, g.err
	}
	return g.cards.Send(ctx, address, text, part)
}

func TestPipelineAnAnswerThatCannotBeSentClosesItsTurnAndTheNextTurnRuns(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		gate := &gatedSend{cards: ch, text: "after [channel: example, modality: text]\none", sending: make(chan struct{}), release: make(chan struct{}), err: errNoChat}
		p := parts(t, gate)
		logged := logs(&p)
		eng := inSession()
		p.Engine = eng
		stop := running(t, p)

		handed := make(chan error, 1)
		go func() { handed <- ch.Hand(message("one", "one")) }()
		<-gate.sending
		// two enters the journal before one's send fails.
		say(t, ch, message("two", "two"))
		close(gate.release)
		if err := <-handed; err != nil {
			t.Fatalf("Hand(one) = %v; want nil", err)
		}
		synctest.Wait()

		want := []string{string(sendFailed) + ` {"error":"the platform refused the message: no such chat","refused":true}`}
		if closed := answerEnds(t, p.Journal); !slices.Equal(closed, want) {
			t.Errorf("the turn of one was closed by %q; want %q", closed, want)
		}
		if got := logged(); strings.Count(got, `"level":"ERROR","msg":"answer not delivered"`) != 1 {
			t.Errorf("the agent logged %s; want one error answer not delivered", got)
		}
		notice := sendRefusedNotice(0, "the platform refused the message: no such chat")
		requests := eng.Requests()
		if len(requests) != 2 || !slices.ContainsFunc(requests[1].Messages, func(m dialog.Message) bool { return m.Text() == notice }) {
			t.Errorf("the engine was asked %+v; want exactly 2 calls (no failure: turn) holding %q", requests, notice)
		}
		if origins := data(t, p.Journal, inputReceived); slices.ContainsFunc(origins, func(s string) bool { return strings.Contains(s, failureOrigin) }) {
			t.Errorf("journal has unexpected failure: origin in %v", origins)
		}
		if got, want := ch.Calls(), []string{"send 4242: after [channel: example, modality: text]\ntwo"}; !slices.Equal(got, want) {
			t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
		}
		if err := stop(); err != nil {
			t.Errorf("Run() = %v; want nil, returned only at the stop", err)
		}
	})
}

func TestPipelineTheModelIsToldOfTheAnswerThatWasNotDelivered(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		eng := enginetest.New(enginetest.Answer("ok"))
		p.Engine = eng
		seq := add(t, p.Journal, input(t, "example:1", inputData{Kind: kindMessage, Channel: "example", Address: owner, Message: user("one")}))
		add(t, p.Journal, mustEvent(t, seq, turnStarted, noData{}))
		add(t, p.Journal, mustEvent(t, seq, modelReplied, repliedData{Message: assistant("after one"), Session: "s1", Engine: engineName}))
		add(t, p.Journal, mustEvent(t, seq, turnFinished, finishedData{}))
		add(t, p.Journal, stored(seq, answerUndelivered, `{"error":"E"}`))

		serve(t, p, ch)

		want := []dialog.Message{
			user("[channel: example, modality: text]\none"), assistant("after one"),
			user(sendRefusedNotice(0, "E")), user("[notice]\n" + failureWakeText),
		}
		if got := eng.Requests(); len(got) != 1 || got[0].Session != "s1" || !reflect.DeepEqual(got[0].Messages, want) {
			t.Errorf("the engine was asked %+v; want one request of %v in the session s1", got, want)
		}
	})
}

// cards is a channel with approval cards and nothing else.
type cards interface {
	channel.Channel
	channel.Approvals
}

// failingPart is a channel whose send of the message part of the text fails with err, counted in failed and not
// recorded by the channel under it.
type failingPart struct {
	cards
	text   string
	part   int
	err    error
	failed int
}

func (c *failingPart) Send(ctx context.Context, address, text string, part int) (bool, error) {
	if text == c.text && part == c.part {
		c.failed++
		return false, c.err
	}
	return c.cards.Send(ctx, address, text, part)
}

func TestPipelineAFailedMessageOfALongAnswerTellsTheModelHowManyArrived(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		ch.Messages("after [channel: example, modality: text]\none", 3)
		failing := &failingPart{cards: ch, text: "after [channel: example, modality: text]\none", part: 1, err: errors.New("E")}
		p := parts(t, failing)
		eng := inSession()
		p.Engine = eng

		serve(t, p, ch, message("one", "one"))

		if got, want := answerEnds(t, p.Journal), []string{string(answerPart) + " {}", string(sendFailed) + ` {"error":"E"}`}; !slices.Equal(got, want) || len(data(t, p.Journal, answerDelivered)) != 1 {
			t.Errorf("the turn ends with %q and delivered %d; want %q and 1", got, len(data(t, p.Journal, answerDelivered)), want)
		}
		if got, want := ch.Calls(), []string{"send 4242 0: after [channel: example, modality: text]\none", "send 4242: after [notice]\n" + failureWakeText}; !slices.Equal(got, want) || failing.failed != 1 {
			t.Errorf("the channel %s was called %q and the message 1 was sent %d times; want %q and once", ch.Name(), got, failing.failed, want)
		}
		notice := sendFailedNotice(1, "E")
		if requests := eng.Requests(); len(requests) != 2 || !slices.ContainsFunc(requests[1].Messages, func(m dialog.Message) bool { return m.Text() == notice }) {
			t.Errorf("the engine was asked %+v; want the failure call to hold %q", requests, notice)
		}
	})
}

func TestPipelineTheCoreItselfSendsNothingAgainAfterAFailedSend(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		failing := &failingPart{cards: ch, text: "after [channel: example, modality: text]\none", part: 0, err: errUnreachable}
		p := parts(t, failing)
		eng := inSession()
		p.Engine = eng
		stop := running(t, p)
		say(t, ch, message("one", "one"))

		if got, want := answerEnds(t, p.Journal), []string{string(sendFailed) + ` {"error":"no route to the platform"}`}; !slices.Equal(got, want) || len(data(t, p.Journal, answerDelivered)) != 1 {
			t.Errorf("the turn ends with %q and delivered %d; want %q and 1", got, len(data(t, p.Journal, answerDelivered)), want)
		}
		if got, want := ch.Calls(), []string{"send 4242: after [notice]\n" + failureWakeText}; !slices.Equal(got, want) || failing.failed != 1 || len(eng.Requests()) != 2 {
			t.Errorf("the channel %s was called %q, failed %d times, and the engine %d times; want %q, once and 2 calls", ch.Name(), got, failing.failed, len(eng.Requests()), want)
		}
		if err := stop(); err != nil {
			t.Errorf("Run() = %v; want nil, returned only at the stop", err)
		}
	})
}

func TestPipelineATurnFailedTextThatCannotBeSentClosesItsTurn(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		failing := &failingPart{cards: ch, text: "Turn failed: X", part: 0, err: errors.New("E")}
		p := parts(t, failing)
		eng := enginetest.New(func(_ context.Context, req engine.Request) (engine.Reply, error) {
			if strings.HasSuffix(req.Messages[len(req.Messages)-1].Text(), "one") {
				return engine.Reply{}, errors.New("X")
			}
			return engine.Reply{Message: assistant("recovered")}, nil
		})
		p.Engine = eng

		serve(t, p, ch, message("one", "one"))

		finished, ends := data(t, p.Journal, turnFinished), answerEnds(t, p.Journal)
		if finished[len(finished)-2] != `{"error":"X"}` || !slices.Equal(ends, []string{string(sendFailed) + ` {"error":"E"}`}) || len(data(t, p.Journal, answerDelivered)) != 1 {
			t.Errorf("the turns finished with %q, ends with %q, delivered %d; want error X then %s E and 1 delivered", finished, ends, len(data(t, p.Journal, answerDelivered)), sendFailed)
		}
		if got, want := ch.Calls(), []string{"send 4242: recovered"}; !slices.Equal(got, want) || failing.failed != 1 || len(eng.Requests()) != 2 {
			t.Errorf("the channel %s was called %q, failed %d times, and the engine %d times; want %q, once and 2 calls", ch.Name(), got, failing.failed, len(eng.Requests()), want)
		}
	})
}

// Pipeline: An untold send.failed in an existing journal wakes the model on start.
func TestPipelineAJournalThatHoldsAnswerUndeliveredAndSendFailedIsReadAtTheStart(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		eng := enginetest.New(enginetest.Answer("ok"))
		p.Engine = eng
		for origin, end := range map[string]journal.Event{
			"example:1": stored(0, answerUndelivered, `{"error":"E"}`),
			"example:2": stored(0, sendFailed, `{"error":"E"}`),
		} {
			seq := add(t, p.Journal, input(t, origin, inputData{Kind: kindMessage, Channel: "example", Address: owner, Message: user("one")}))
			add(t, p.Journal, mustEvent(t, seq, turnStarted, noData{}))
			add(t, p.Journal, mustEvent(t, seq, modelReplied, repliedData{Message: assistant("after one")}))
			add(t, p.Journal, mustEvent(t, seq, turnFinished, finishedData{}))
			end.Turn = seq
			add(t, p.Journal, end)
		}

		// The first start sees the untold send.failed and runs one failure turn; the second start runs none.
		serve(t, p, ch)
		if got, want := ch.Calls(), []string{"send 4242: ok"}; !slices.Equal(got, want) || len(eng.Requests()) != 1 {
			t.Errorf("after first start: channel %q, engine %d; want %q and 1", got, len(eng.Requests()), want)
		}
		serve(t, p, ch)
		if got := ch.Calls(); len(got) != 1 || len(eng.Requests()) != 1 {
			t.Errorf("after second start: channel %q, engine %d; want no new calls", got, len(eng.Requests()))
		}
	})
}

// stalledSend is a channel whose every send waits until its context ends and returns the context's error.
type stalledSend struct{ cards }

func (stalledSend) Send(ctx context.Context, _, _ string, _ int) (bool, error) {
	<-ctx.Done()
	return false, ctx.Err()
}

func TestPipelineASendCutShortByTheStopLeavesTheTurnToTheNextStart(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, stalledSend{ch})
		logged := logs(&p)
		stop := running(t, p)
		say(t, ch, message("one", "one"))

		if err := stop(); err != nil {
			t.Errorf("Run() = %v; want nil", err)
		}
		if got := answerEnds(t, p.Journal); len(got) != 0 {
			t.Errorf("the send cut short left %q in the journal; want nothing after the turn's end", got)
		}
		if got := logged(); strings.Contains(got, "answer not delivered") {
			t.Errorf("the agent logged %s; want no answer not delivered at the stop", got)
		}
	})
}

func TestPipelineAnOpenTurnOfAChannelTheCoreDoesNotRunStopsTheStart(t *testing.T) {
	t.Parallel()
	_, p := example(t)
	eng := enginetest.New(enginetest.Answer("ok"))
	p.Engine = eng
	add(t, p.Journal, input(t, "gone:one", inputData{Kind: kindMessage, Channel: "gone", Address: owner, Message: user("one")}))
	a, err := New(p)
	if err != nil {
		t.Fatal(err)
	}

	err = a.Start(t.Context())

	if want := `turn gone:one names the channel "gone", which the core does not run`; err == nil || err.Error() != want {
		t.Errorf("Start() = %v; want %s", err, want)
	}
	if got := eng.Requests(); len(got) != 0 {
		t.Errorf("the engine was called %d times; want no call", len(got))
	}
}

func TestPipelineAnAnswerTheJournalHoldsUnsentIsSentAtTheStart(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		p.Engine = replying(func(text string) (string, dialog.Usage, error) { return "after " + text, dialog.Usage{}, nil })
		seq := add(t, p.Journal, input(t, "example:one", inputData{Kind: kindMessage, Channel: "example", Address: owner, Message: user("one")}))
		add(t, p.Journal, mustEvent(t, seq, turnStarted, noData{}))
		add(t, p.Journal, mustEvent(t, seq, modelReplied, repliedData{Message: assistant("after one")}))
		add(t, p.Journal, mustEvent(t, seq, turnFinished, finishedData{}))

		serve(t, p, ch, message("two", "two"))

		if got, want := ch.Calls(), []string{"send 4242: after one", "send 4242: after [channel: example, modality: text]\ntwo"}; !slices.Equal(got, want) {
			t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
		}
		if got := data(t, p.Journal, answerDelivered); len(got) != 2 {
			t.Errorf("the journal holds %d answer.delivered; want one of each turn", len(got))
		}
	})
}

func TestPipelineAnAnswerOfThreeMessagesIsRecordedMessageByMessage(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		ch.Messages("ok", 3)

		serve(t, p, ch, message("7", "one"))

		if got, want := ch.Calls(), []string{"send 4242 0: ok", "send 4242 1: ok", "send 4242 2: ok"}; !slices.Equal(got, want) {
			t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
		}
		want := []string{string(inputReceived), string(turnStarted), string(modelReplied), string(turnFinished), string(answerPart), string(answerPart), string(answerDelivered)}
		if got := typesAfter(t, p.Journal, greeting); !slices.Equal(got, want) {
			t.Errorf("the journal holds %v; want %v", got, want)
		}
	})
}

func TestPipelineAStartContinuesAnAnswerFromTheMessageAfterTheLastRecordedOne(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		ch.Messages("long answer", 3)
		seq := add(t, p.Journal, input(t, "example:1", inputData{Kind: kindMessage, Channel: "example", Address: owner, Message: user("one")}))
		add(t, p.Journal, mustEvent(t, seq, turnStarted, noData{}))
		add(t, p.Journal, mustEvent(t, seq, modelReplied, repliedData{Message: assistant("long answer")}))
		add(t, p.Journal, mustEvent(t, seq, turnFinished, finishedData{}))
		last := add(t, p.Journal, mustEvent(t, seq, answerPart, noData{}))

		if err := running(t, p)(); err != nil {
			t.Errorf("Run() = %v; want nil", err)
		}
		if got, want := ch.Calls(), []string{"send 4242 1: long answer", "send 4242 2: long answer"}; !slices.Equal(got, want) {
			t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
		}
		if got, want := typesAfter(t, p.Journal, last), []string{string(answerPart), string(answerDelivered)}; !slices.Equal(got, want) {
			t.Errorf("the journal gained %v; want %v", got, want)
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

		serve(t, p, ch, message("7", "ok"))

		events := read(t, p.Journal)
		if last := events[len(events)-1]; last.Type != string(answerWithheld) || string(last.Data) != "{}" || ch.Calls() != nil {
			t.Errorf("the journal ends with %s holding %s and the channel was called %q; want %s holding {} and no call",
				last.Type, last.Data, ch.Calls(), answerWithheld)
		}
	})
}

func TestPipelineASilentTurnIsClosedAfterARestart(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		eng := enginetest.New(enginetest.Answer("ok"))
		p.Engine = eng
		seq := add(t, p.Journal, input(t, "example:1", inputData{Kind: kindMessage, Channel: "example", Address: owner, Message: user("ok")}))
		add(t, p.Journal, mustEvent(t, seq, turnStarted, noData{}))
		add(t, p.Journal, mustEvent(t, seq, modelReplied, repliedData{Message: assistant(silence)}))
		add(t, p.Journal, mustEvent(t, seq, turnFinished, finishedData{}))
		add(t, p.Journal, mustEvent(t, seq, answerWithheld, noData{}))

		if err := running(t, p)(); err != nil {
			t.Errorf("Run() = %v; want nil", err)
		}
		if len(eng.Requests()) != 0 || len(ch.Calls()) != 0 {
			t.Errorf("the engine was asked %+v and the channel %s called %q; want neither", eng.Requests(), ch.Name(), ch.Calls())
		}
	})
}

func TestPipelineMessageOfAStrangerGetsTheStrangersReply(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)

		serve(t, p, ch, channel.Inbound{ID: "7", Sender: "41", Address: "41", Text: "hello"}, message("8", "second"))

		if got, want := ch.Calls(), []string{"send 41: " + stranger, "send 4242: ok"}; !slices.Equal(got, want) {
			t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
		}
		want := `{"kind":"message","channel":"example","address":"4242","user":"owner","modality":"text","message":{"role":"user","parts":[{"type":"text","content":"second"}]}}`
		if got := data(t, p.Journal, inputReceived)[1:]; !slices.Equal(got, []string{want}) {
			t.Errorf("the journal keeps the inputs %s; want the one of the owner %s", got, want)
		}
	})
}

// Pipeline: A person Duq knows who is not the owner is a stranger.
func TestAPersonDuqKnowsWhoIsNotTheOwnerIsAStranger(t *testing.T) {
	t.Parallel()
	const guest = "41"
	for _, c := range []struct {
		name string
		m    channel.Inbound
		want []string
	}{
		{name: "a_text", m: channel.Inbound{ID: "7", Sender: guest, Address: guest, Text: "hello"}, want: []string{"send 41: " + stranger}},
		{name: "a_press_on_an_approval_card", m: channel.Inbound{ID: "7", Sender: guest, Address: guest, Press: channel.ApprovalPress{ID: "1-1", Approved: true}}},
		{name: "a_press_on_a_choice", m: choice("7", guest, "probe:one")},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ch, p := example(t)
				ids := identitytest.New()
				for _, sender := range []string{owner, guest} {
					account := identity.Account{Channel: ch.Name(), ExternalID: sender, Address: sender}
					if sender == guest {
						ids.Know(account)
					} else if err := ids.PairOwner(t.Context(), account); err != nil {
						t.Fatal(err)
					}
				}
				probe := commandtest.New("probe", command.Reply{Text: "probed"}, nil)
				p.Identity, p.Commands = ids, []command.Command{probe}

				serve(t, p, ch, c.m)

				if got := ch.Calls(); !slices.Equal(got, c.want) {
					t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, c.want)
				}
				if got := typesAfter(t, p.Journal, greeting); len(got) != 0 || len(probe.Calls()) != 0 {
					t.Errorf("the journal holds %v and the command ran %v; want nothing", got, probe.Calls())
				}
			})
		})
	}
}

func TestAMessageThatIsNotKeptGetsItsFixedReply(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		m    channel.Inbound
		want string
	}{
		{
			name: "a_strangers_text",
			m:    channel.Inbound{ID: "7", Sender: "41", Address: "41", Text: "hello"},
			want: "send 41: " + stranger,
		},
		{
			// Pipeline: A stranger's textless message gets the stranger's reply.
			name: "a_strangers_message_without_text",
			m:    channel.Inbound{ID: "7", Sender: "41", Address: "41"},
			want: "send 41: " + stranger,
		},
		{
			name: "Pipeline_A_strangers_start_gets_the_strangers_reply",
			m:    channel.Inbound{ID: "7", Sender: "41", Address: "41", Text: "/start", Command: "start"},
			want: "send 41: " + stranger,
		},
		{
			// Pipeline: A stranger's engine command gets the stranger's reply.
			// Pipeline: A stranger connects nothing.
			name: "a_strangers_command_of_the_core",
			m:    channel.Inbound{ID: "7", Sender: "41", Address: "41", Text: "/probe one", Command: "probe", Words: []string{"one"}},
			want: "send 41: " + stranger,
		},
		// Pipeline: The owner's textless message gets the fixed reply.
		{name: "the_owners_message_without_text", m: message("7", ""), want: "send 4242: " + onlyText},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ch, p := example(t)
				probe := commandtest.New("probe", command.Reply{Text: "probed"}, nil)
				p.Commands = []command.Command{probe}

				serve(t, p, ch, c.m)

				if got, want := ch.Calls(), []string{c.want}; !slices.Equal(got, want) {
					t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
				}
				if got := typesAfter(t, p.Journal, greeting); len(got) != 0 || len(probe.Calls()) != 0 {
					t.Errorf("the journal holds %v and the command ran %v; want nothing", got, probe.Calls())
				}
			})
		})
	}
}

func TestAReplyOfTheCoreThatCannotBeSentIsLoggedAndTheMessageIsHandled(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		m    channel.Inbound
		// ran is how many times the command engine ran.
		ran int
		// kept are the types of the events the journal then holds.
		kept []string
		// engineCalls is how many times the engine ran.
		engineCalls int
	}{
		{
			name: "Pipeline_A_strangers_reply_that_cannot_be_sent_is_logged_and_the_message_is_handled",
			m:    channel.Inbound{ID: "7", Sender: "41", Address: "41", Text: "hello"},
		},
		{
			name:        "Pipeline_A_fixed_reply_that_cannot_be_sent_is_logged_and_the_message_is_handled",
			m:           message("7", ""),
			kept:        []string{string(inputReceived), string(turnStarted), string(modelReplied), string(turnFinished), string(answerDelivered)},
			engineCalls: 1,
		},
		{
			name:        "Pipeline_A_commands_reply_that_cannot_be_sent_is_logged_and_the_message_is_handled",
			m:           channel.Inbound{ID: "7", Sender: owner, Address: owner, Text: "/engine", Command: "engine"},
			ran:         1,
			kept:        []string{string(inputReceived), string(turnStarted), string(faultNoted), string(turnFinished), string(answerWithheld), string(inputReceived), string(turnStarted), string(modelReplied), string(turnFinished), string(answerDelivered)},
			engineCalls: 1,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ch := channeltest.New("example")
				failing := &failingPart{cards: ch, text: onlyText, part: 0, err: errUnreachable}
				if c.name == "Pipeline_A_commands_reply_that_cannot_be_sent_is_logged_and_the_message_is_handled" {
					failing.text = "Engine: native"
				}
				if c.name == "Pipeline_A_strangers_reply_that_cannot_be_sent_is_logged_and_the_message_is_handled" {
					failing.text = stranger
				}
				p := parts(t, failing)
				logged := logs(&p)
				eng := enginetest.New(enginetest.Answer("ok"))
				p.Engine = eng
				engineCommand := commandtest.New("engine", command.Reply{Text: "Engine: native"}, nil)
				p.Commands = []command.Command{engineCommand}
				stop := running(t, p)

				if err := ch.Hand(c.m); err != nil {
					t.Errorf("Hand(%+v) = %v; want nil", c.m, err)
				}
				synctest.Wait()
				if err := stop(); err != nil {
					t.Errorf("Run() = %v; want nil", err)
				}
				if got := logged(); strings.Count(got, `"level":"ERROR","msg":"reply not sent"`) != 1 || !strings.Contains(got, errUnreachable.Error()) {
					t.Errorf("the agent logged %s; want one error reply not sent with %v", got, errUnreachable)
				}
				if got := typesAfter(t, p.Journal, greeting); !slices.Equal(got, c.kept) || len(engineCommand.Calls()) != c.ran || len(eng.Requests()) != c.engineCalls {
					t.Errorf("the journal holds %v, engineCommand ran %d, engine ran %d; want %v, %d, %d", got, len(engineCommand.Calls()), len(eng.Requests()), c.kept, c.ran, c.engineCalls)
				}
			})
		})
	}
}

// logBuffer is what a log of a test has written.
type logBuffer struct {
	mu      sync.Mutex
	written strings.Builder
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.written.Write(p)
}

// logs makes the agent of the parts log in JSON to a buffer, and returns what it has logged so far.
func logs(p *Parts) func() string {
	b := &logBuffer{}
	p.Log = slog.New(slog.NewJSONHandler(b, nil))
	return func() string {
		b.mu.Lock()
		defer b.mu.Unlock()
		return b.written.String()
	}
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

// Pipeline: A journal that fails does not confirm the message.
func TestAJournalThatFailsDoesNotConfirmTheMessage(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		j := &failingJournal{Journal: p.Journal}
		p.Journal = j
		stop := running(t, p)
		j.failing.Store(true)

		if err := ch.Hand(message("7", "hello")); !errors.Is(err, errJournal) {
			t.Errorf("Hand(hello) with a failing journal = %v; want %v", err, errJournal)
		}
		synctest.Wait() // the failure ends Run by itself before the core is stopped.
		if err := stop(); !errors.Is(err, errJournal) {
			t.Errorf("Run() with a failing journal = %v; want %v", err, errJournal)
		}
	})
}

// Pipeline: An input appended before a stop is answered after the start.
func TestPipelineAnInterruptedTurnIsGivenToTheEngineAgainWithoutASession(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		eng := replying(func(text string) (string, dialog.Usage, error) { return "after " + text, dialog.Usage{}, nil })
		p.Engine = eng
		answered(t, p.Journal, "example:1", "first", "one", "kept")
		seq := add(t, p.Journal, input(t, "example:2", inputData{Kind: kindMessage, Channel: "example", Address: owner, Message: user("second")}))
		add(t, p.Journal, mustEvent(t, seq, turnStarted, noData{}))
		add(t, p.Journal, input(t, "example:3", inputData{Kind: kindMessage, Channel: "example", Address: owner, Message: user("third")}))

		if err := running(t, p)(); err != nil {
			t.Fatalf("Run() = %v; want nil", err)
		}
		if got, want := eng.Requests(), []dialog.Message{user("[channel: example, modality: text]\nfirst"), assistant("one"), user("[channel: example, modality: text]\nsecond")}; len(got) != 2 || got[0].Session != "" || !reflect.DeepEqual(got[0].Messages, want) {
			t.Errorf("the engine was asked %+v; want two requests, the first of %+v in a new session", got, want)
		}
		if got, want := ch.Calls(), []string{"send 4242: after [channel: example, modality: text]\nsecond", "send 4242: after [channel: example, modality: text]\nthird"}; !slices.Equal(got, want) {
			t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
		}
		if got := data(t, p.Journal, turnStarted); len(got) != 3 {
			t.Errorf("the journal holds %d turn.started; want 3, one for each turn", len(got))
		}
	})
}

// Pipeline: A start on a finished turn whose answer was not sent keeps the session.
func TestAStartOnAFinishedTurnWhoseAnswerWasNotSentKeepsTheSession(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		eng := replying(func(text string) (string, dialog.Usage, error) { return "after " + text, dialog.Usage{}, nil })
		p.Engine = eng
		seq := add(t, p.Journal, input(t, "example:1", inputData{Kind: kindMessage, Channel: "example", Address: owner, Message: user("first")}))
		add(t, p.Journal, mustEvent(t, seq, turnStarted, noData{}))
		add(t, p.Journal, mustEvent(t, seq, modelReplied, repliedData{Message: assistant("one"), Session: "kept", Engine: engineName}))
		add(t, p.Journal, mustEvent(t, seq, turnFinished, finishedData{}))

		serve(t, p, ch, message("2", "second"))

		if got, want := eng.Requests(), []dialog.Message{user("[channel: example, modality: text]\nfirst"), assistant("one"), user("[channel: example, modality: text]\nsecond")}; len(got) != 1 || got[0].Session != "kept" || !reflect.DeepEqual(got[0].Messages, want) {
			t.Errorf("the engine was asked %+v; want one request of %+v in the session kept", got, want)
		}
		if got, want := ch.Calls(), []string{"send 4242: one", "send 4242: after [channel: example, modality: text]\nsecond"}; !slices.Equal(got, want) {
			t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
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

// Pipeline: A step cut by the stop of the engine's service is taken again.
func TestPipelineAStepCutByTheStopOfTheEnginesServiceIsTakenAgain(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		cut := true
		eng := replying(func(text string) (string, dialog.Usage, error) {
			if strings.HasSuffix(text, "second") && cut {
				cut = false
				return "", dialog.Usage{}, fmt.Errorf("the stream ended: %w", engine.ErrUnreachable)
			}
			return "after " + text, dialog.Usage{}, nil
		})
		p.Engine = eng

		talk(t, ch, p, "first", "second")

		got := eng.Requests()
		if want := []dialog.Message{user("[channel: example, modality: text]\nfirst"), assistant("after [channel: example, modality: text]\nfirst"), user("[channel: example, modality: text]\nsecond")}; len(got) != 3 || got[1].Session != "kept" ||
			got[2].Session != "" || !reflect.DeepEqual(got[2].Messages, want) {
			t.Errorf("the engine was asked %+v; want three requests, the last of %+v in a new session", got, want)
		}
		if got, want := ch.Calls(), []string{"send 4242: after [channel: example, modality: text]\nfirst", "send 4242: after [channel: example, modality: text]\nsecond"}; !slices.Equal(got, want) {
			t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
		}
		if started, finished := data(t, p.Journal, turnStarted), data(t, p.Journal, turnFinished); len(started) != 2 || slices.ContainsFunc(finished, func(d string) bool { return d != "{}" }) {
			t.Errorf("the journal holds the turn.started %q and the turn.finished %q; want one turn.started for each message and no error", started, finished)
		}
	})
}
