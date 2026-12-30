package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/grpc/test/bufconn"

	"github.com/duq-ecosystem/duq/internal/agent"
	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	channeladapter "github.com/duq-ecosystem/duq/internal/channel/adapter"
	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/environment"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
	"github.com/duq-ecosystem/duq/internal/programs"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
	"github.com/duq-ecosystem/duq/internal/speech"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/triggers"
	triggersrunner "github.com/duq-ecosystem/duq/internal/triggers/runner"
	"github.com/duq-ecosystem/duq/internal/triggers/triggerstest"
)

// idle is a listener in memory nobody connects to: Accept waits until the test breaks it or it is closed.
type idle struct {
	broken chan error
	closed chan struct{}
	once   sync.Once
}

func (l *idle) Accept() (net.Conn, error) {
	select {
	case err := <-l.broken:
		return nil, err
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *idle) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *idle) Addr() net.Addr { return &net.UnixAddr{Name: "memory", Net: "unix"} }

// served is a core that serves in memory: what it opens outside its process, its two listeners, and its database,
// which answers the ping of the start, and a later one only when its context has ended.
type served struct {
	open  outside
	http  *bufconn.Listener
	nest  *idle
	nodes *idle
	// asked is closed when the database is pinged after the start; pings counts the pings and closed the closings
	// of the database.
	asked         chan struct{}
	pings, closed atomic.Int32
}

// serving returns listening whose listeners stay open and whose engine cannot be reached: the first listener the
// core opens is the one of HTTP, the second the one of nest, and the third the one of the nodes.
func serving(t *testing.T) *served {
	t.Helper()
	s := &served{
		open: listening(t), http: bufconn.Listen(1 << 10),
		nest:  &idle{broken: make(chan error, 1), closed: make(chan struct{})},
		nodes: &idle{broken: make(chan error, 1), closed: make(chan struct{})}, asked: make(chan struct{}),
	}
	listeners := make(chan net.Listener, 3)
	listeners <- s.http
	listeners <- s.nest
	listeners <- s.nodes
	s.open.listen = func(context.Context, string) (net.Listener, error) { return <-listeners, nil }
	s.open.clientTLS = func(context.Context, string, string, string) (net.Listener, error) {
		return &idle{broken: make(chan error, 1), closed: make(chan struct{})}, nil
	}
	s.open.serviceDial = func(context.Context, string) (net.Conn, error) { return nil, errors.New("no engine") }
	inMemory := s.open.database
	s.open.database = func(ctx context.Context, dsn, key string) (database, error) {
		db, err := inMemory(ctx, dsn, key)
		db.ping = func(ctx context.Context) error {
			if s.pings.Add(1) == 1 {
				return nil
			}
			close(s.asked)
			<-ctx.Done()
			return ctx.Err()
		}
		db.close = func() { s.closed.Add(1) }
		return db, err
	}
	return s
}

// health asks the core for its health over its listener of HTTP and returns where the status of the answer comes,
// or zero when the request failed.
func (s *served) health(t *testing.T) <-chan int {
	t.Helper()
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) { return s.http.DialContext(ctx) },
	}}
	t.Cleanup(client.CloseIdleConnections)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://core"+programs.HealthPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	status := make(chan int, 1)
	go func() {
		resp, err := client.Do(req)
		if err != nil {
			status <- 0
			return
		}
		status <- resp.StatusCode
		if err := resp.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	return status
}

func TestPipelineAPartThatFailsEndsARequestUnderWay(t *testing.T) {
	t.Parallel()
	s := serving(t)
	p := coreProgram(t, s.open, "", "rev", coreEnvironment(t))
	exited := make(chan int, 1)
	go func() { exited <- run(p, nil) }()
	answered := s.health(t)
	<-s.asked

	s.nodes.broken <- errors.New("broken")

	if code, stderr := <-exited, read(t, p.err.Name()); code != 1 || stderr != "duq: broken\n" {
		t.Errorf("duq whose listener of the nodes failed exited with %d, stderr %q; want 1 and duq: broken", code, stderr)
	}
	if status := <-answered; status != http.StatusServiceUnavailable {
		t.Errorf("the request under way was answered with %d; want %d", status, http.StatusServiceUnavailable)
	}
}

// stopping is a journal whose first read ends the context of the core's function and returns the error of its own.
type stopping struct {
	journal.Journal
	stop context.CancelFunc
}

func (j stopping) Read(ctx context.Context, _ int64) ([]journal.Event, error) {
	j.stop()
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestPipelineAStopWhileTheAgentStartsIsNoError(t *testing.T) {
	t.Parallel()
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	open := listening(t)
	inMemory := open.database
	open.database = func(ctx context.Context, dsn, key string) (database, error) {
		db, err := inMemory(ctx, dsn, key)
		db.journal = stopping{db.journal, stop}
		return db, err
	}

	if err := coreProgram(t, open, "", "rev", coreEnvironment(t)).run(ctx, nil); err != nil {
		t.Errorf("duq stopped while its agent read the journal ended with %v; want no error", err)
	}
}

// Every goroutine of a test in a bubble must have ended when the test returns: the bubble fails one that is left.
func TestPipelineAStopAnswersTheRequestUnderWayAndEndsTheCore(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		s := serving(t)
		p := coreProgram(t, s.open, "", "rev", coreEnvironment(t))
		ended := make(chan error, 1)
		go func() { ended <- p.run(ctx, nil) }()
		answered := s.health(t)
		<-s.asked

		stop()

		if err := <-ended; err != nil {
			t.Errorf("duq stopped while it served ended with %v; want no error", err)
		}
		if status := <-answered; status != http.StatusServiceUnavailable {
			t.Errorf("the request under way was answered with %d; want %d", status, http.StatusServiceUnavailable)
		}
		<-s.nest.closed
		<-s.nodes.closed
		if _, err := s.http.Dial(); err == nil {
			t.Error("the listener of HTTP takes a connection after the stop; want it closed")
		}
		if n := s.closed.Load(); n != 1 {
			t.Errorf("the database was closed %d times; want once", n)
		}
	})
}

// unlistening is listening whose channel is ch, whose database counts its closings, and whose listener fails the
// test when it is opened.
func unlistening(t *testing.T, ch channeladapter.Checked) (open outside, closed *atomic.Int32) {
	t.Helper()
	open, closed = listening(t), &atomic.Int32{}
	open.channels = only(channeladapter.Adapter{New: func(func(string) (string, bool), string, *slog.Logger) (channeladapter.Checked, error) {
		return ch, nil
	}})
	open.listen = closedOutside(t).listen
	inMemory := open.database
	open.database = func(ctx context.Context, dsn, key string) (database, error) {
		db, err := inMemory(ctx, dsn, key)
		db.close = func() { closed.Add(1) }
		return db, err
	}
	return open, closed
}

func TestPipelineACredentialThePlatformRefusesStopsTheCoreBeforeItListens(t *testing.T) {
	t.Parallel()
	ch := channeltest.New(channelName)
	ch.Fail(errors.New("refused"))
	open, closed := unlistening(t, ch)

	r := runCoreWith(t, open, "rev", coreEnvironment(t))

	if r.code != 1 || r.stderr != "duq: refused\n" || closed.Load() != 1 {
		t.Errorf("duq whose platform refuses the credential left %+v and closed its database %d times; want 1, duq: refused, once",
			r, closed.Load())
	}
}

func TestPipelineACoreWhoseAgentCannotBeBuiltLeavesNothingOpen(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		open, closed := unlistening(t, channeltest.New(channelName).Pairing())

		// The program's function is called below the one that takes the signals, which no bubble holds.
		err := coreProgram(t, open, "", "rev", coreEnvironment(t)).run(t.Context(), nil)

		if err == nil || !strings.Contains(err.Error(), channelName) || closed.Load() != 1 {
			t.Errorf("duq on a channel without approval cards ended with %v and closed its database %d times; want an error naming %s, once",
				err, closed.Load(), channelName)
		}
	})
}

func TestPipelineANodeListenerThatCannotBeOpenedClosesTheHTTPListener(t *testing.T) {
	t.Parallel()
	open := listening(t)
	first := &idle{closed: make(chan struct{})}
	second := &idle{closed: make(chan struct{})}
	listeners := make(chan net.Listener, 2)
	listeners <- first
	listeners <- second
	open.listen = func(context.Context, string) (net.Listener, error) {
		select {
		case l := <-listeners:
			return l, nil
		default:
			return nil, errors.New("in use")
		}
	}

	r := runCoreWith(t, open, "rev", coreEnvironment(t))

	if want := (ran{code: 1, stderr: "duq: DUQ_NODES_ADDR: in use\n"}); r.code != want.code || r.stderr != want.stderr {
		t.Errorf("duq whose listener of the nodes cannot be opened left %+v; want %+v", r, want)
	}
	for name, l := range map[string]*idle{"HTTP": first, "nest": second} {
		select {
		case <-l.closed:
		default:
			t.Errorf("the listener of %s is open after the refusal of nodes; want it closed", name)
		}
	}
}

type clientButtonChannel struct {
	*channeltest.Channel
	sent []string
	err  error
}

func (c *clientButtonChannel) SendClient(_ context.Context, addr, text, label, url string) error {
	c.sent = append(c.sent, addr+"|"+text+"|"+label+"|"+url)
	return c.err
}

func (c *clientButtonChannel) SetClient(context.Context, string, string, string) error {
	return nil
}

func TestLaunchValidator(t *testing.T) {
	t.Parallel()
	sec := secretstest.New()
	id := identitytest.New()
	cfg := setup{
		channel: "tg",
		channels: map[string]channeladapter.Adapter{
			"tg": {
				ValidateLaunch: func(raw, cred string, _ time.Duration) (string, error) {
					if raw == "good" && cred == "bot-tok" {
						return "ext-1", nil
					}
					if raw == "other" {
						return "ext-2", nil
					}
					return "", errors.New("bad signature")
				},
			},
		},
	}
	cfg.ClientLaunchAge = environment.Seconds{Positive: 60}
	db := database{secrets: sec, identity: id}

	// Missing credential in secrets fails validation.
	v, err := launchValidator(t.Context(), cfg, db)
	if err != nil {
		t.Fatalf("launchValidator(no cred): %v", err)
	}
	if err := v(t.Context(), "tma good"); err == nil {
		t.Fatal("expected error when credential is absent")
	}

	if err := sec.Put(t.Context(), secrets.Channel("tg"), "bot-tok"); err != nil {
		t.Fatal(err)
	}
	v, err = launchValidator(t.Context(), cfg, db)
	if err != nil {
		t.Fatalf("launchValidator: %v", err)
	}
	if err := v(t.Context(), "bearer good"); err == nil {
		t.Fatal("expected error without tma prefix")
	}
	if err := v(t.Context(), "tma bad"); err == nil {
		t.Fatal("expected error on bad signature")
	}
	if err := v(t.Context(), "tma good"); err == nil {
		t.Fatal("expected error when owner does not exist")
	}

	if err := id.PairOwner(t.Context(), identity.Account{Channel: "tg", ExternalID: "ext-1", Address: "chat-1"}); err != nil {
		t.Fatal(err)
	}
	if err := v(t.Context(), "tma other"); err == nil {
		t.Fatal("expected error for non-owner external ID")
	}
	if err := v(t.Context(), "tma good"); err != nil {
		t.Fatalf("valid owner launch rejected: %v", err)
	}
}

func TestClientButtonSender(t *testing.T) {
	t.Parallel()
	plain := channeltest.New("tg")
	id := identitytest.New()
	if fn := clientButtonSender(plain, "tg", id, "https://duq.example", slog.Default()); fn != nil {
		t.Fatal("expected nil sender for channel without Clients")
	}

	ch := &clientButtonChannel{Channel: plain}
	fn := clientButtonSender(ch, "tg", id, "https://duq.example", slog.New(slog.DiscardHandler))
	if fn == nil {
		t.Fatal("expected non-nil sender")
	}
	// No owner yet: no send.
	fn(t.Context(), "hi", "Open", "/#/add")
	if len(ch.sent) != 0 {
		t.Fatalf("sent without owner: %v", ch.sent)
	}
	// Owner paired on a different channel: no send.
	if err := id.PairOwner(t.Context(), identity.Account{Channel: "other", ExternalID: "1", Address: "a1"}); err != nil {
		t.Fatal(err)
	}
	fn(t.Context(), "hi", "Open", "/#/add")
	if len(ch.sent) != 0 {
		t.Fatalf("sent for wrong channel: %v", ch.sent)
	}
	// Owner account on tg: sends and handles error.
	id2 := identitytest.New()
	if err := id2.PairOwner(t.Context(), identity.Account{Channel: "tg", ExternalID: "2", Address: "chat-2"}); err != nil {
		t.Fatal(err)
	}
	fn2 := clientButtonSender(ch, "tg", id2, "https://duq.example", slog.New(slog.DiscardHandler))
	fn2(t.Context(), "hi", "Open", "/#/add")
	if len(ch.sent) != 1 || ch.sent[0] != "chat-2|hi|Open|https://duq.example/#/add" {
		t.Fatalf("sent = %v", ch.sent)
	}
	ch.err = errors.New("send failed")
	fn2(t.Context(), "hi2", "Open", "/#/add")
}

func TestProgressStarter(t *testing.T) {
	t.Parallel()
	ch := channeltest.New("tg")
	id := identitytest.New()
	if fn := progressStarter(ch.Plain(), "tg", id); fn != nil {
		t.Fatal("expected nil starter for channel without ProgressReporter")
	}
	fn := progressStarter(ch.Progress(), "tg", id)
	if fn == nil {
		t.Fatal("expected non-nil starter")
	}
	if _, err := fn(t.Context(), "job"); err == nil {
		t.Fatal("expected error when owner address is missing")
	}
	if err := id.PairOwner(t.Context(), identity.Account{Channel: "tg", ExternalID: "7", Address: "chat-7"}); err != nil {
		t.Fatal(err)
	}
	h, err := fn(t.Context(), "job")
	if err != nil || h == nil {
		t.Fatalf("StartProgress() = (%v, %v)", h, err)
	}
	if got := ch.Posted(); got != 1 {
		t.Fatalf("posted = %d, want 1", got)
	}
}

func TestServerOnSignalRoutesThroughTriggersRunner(t *testing.T) {
	t.Parallel()
	store := triggerstest.New()
	if _, err := store.Create(t.Context(), triggers.Trigger{
		Name: "watch", Prompt: "act", Kind: triggers.KindEvent, Connector: "hub", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	var fired, fellBack int
	s := &server{log: slog.New(slog.DiscardHandler)}
	s.triggers = triggersrunner.New(triggersrunner.Config{
		Store: store,
		Fire: func(context.Context, string, triggers.Trigger, string) error {
			fired++
			return nil
		},
		FallbackSignal: func(context.Context, string, string, string) error {
			fellBack++
			return nil
		},
	})
	s.onSignal(t.Context(), "hub", "board://feed", "update")
	s.onSignal(t.Context(), "other", "repo://1", "update")
	if fired != 1 || fellBack != 1 {
		t.Fatalf("fired=%d fellBack=%d, want 1 and 1", fired, fellBack)
	}
}

type staticToolSource struct {
	list []tools.Tool
}

func (s staticToolSource) List(context.Context) ([]tools.Tool, error)  { return s.list, nil }
func (staticToolSource) Groups(context.Context) ([]tools.Group, error) { return nil, nil }

func TestEndToEndTriggersAndProactiveApprovalFlow(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("telegram")
		id := identitytest.New()
		if err := id.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
			t.Fatal(err)
		}
		j := journaltest.New()
		store := triggerstest.New()

		var a *agent.Agent
		trigRunner := triggersrunner.New(triggersrunner.Config{
			Store: store,
			Fire: func(ctx context.Context, origin string, trig triggers.Trigger, payload string) error {
				return a.Trigger(ctx, origin, agent.TriggerInput{
					ID: trig.ID, Name: trig.Name, Channel: trig.Channel, Address: trig.Address, Prompt: trig.Prompt, Payload: payload,
				})
			},
		})
		trigTools, err := trigRunner.Tools()
		if err != nil {
			t.Fatal(err)
		}
		allTools := append(slices.Clone(trigTools), tools.Tool{
			Name:         "reboot_node",
			Description:  "Reboot node",
			Consequences: true,
			InputSchema:  json.RawMessage(`{"type":"object"}`),
			Call: func(context.Context, json.RawMessage) (tools.Result, error) {
				return tools.Result{Content: "rebooted"}, nil
			},
		})

		var step int
		eng := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			step++
			switch step {
			case 1:
				// Greet version startup signal silently.
				return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "NO_REPLY")}, nil
			case 2:
				due := time.Now().UTC().Add(10 * time.Second).Format(time.RFC3339)
				res, callErr := req.Tools.Call(ctx, "trigger_create", json.RawMessage(fmt.Sprintf(`{"name":"silent-check","prompt":"check health","at":%q}`, due)))
				if callErr != nil || res.IsError {
					return engine.Reply{}, fmt.Errorf("trigger_create failed (%v): %w", res, callErr)
				}
				return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Reminder set.")}, nil
			case 3:
				return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "NO_REPLY")}, nil
			default:
				if _, callErr := req.Tools.Call(ctx, "reboot_node", json.RawMessage(`{}`)); callErr != nil {
					return engine.Reply{}, callErr
				}
				return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Approval needed.")}, nil
			}
		})

		a, err = agent.New(agent.Parts{
			Log:        slog.New(slog.DiscardHandler),
			Engine:     eng,
			EngineName: "native",
			Gate:       approval.NewGate(staticToolSource{list: allTools}),
			Tools: func(src tools.Source) tools.Provider {
				return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) { return src.List(ctx) })
			},
			Journal:        j,
			Identity:       id,
			Fits:           func(engine.Request) bool { return true },
			KeepTurns:      2,
			Version:        agent.Version{Name: "1.0.0", Notes: func(string) ([]agent.Note, error) { return nil, nil }},
			DefaultChannel: "telegram",
			Channels:       []channel.Channel{ch.Approvals()},
		})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		if err := a.Start(ctx); err != nil {
			t.Fatal(err)
		}
		runnerDone := make(chan error, 1)
		agentDone := make(chan error, 1)
		go func() { runnerDone <- trigRunner.Run(ctx) }()
		go func() { agentDone <- a.Run(ctx) }()
		synctest.Wait()

		// 1. Owner asks to create a 10s trigger.
		ch.Deliver(channel.Inbound{ID: "m1", Sender: "42", Address: "42", Text: "set 10s reminder"})
		synctest.Wait()

		// 2. Advance 11s -> trigger fires -> model replies NO_REPLY -> disabled + LastRunAt set.
		waitCtx, waitCancel := context.WithDeadline(ctx, time.Now().Add(11*time.Second))
		<-waitCtx.Done()
		waitCancel()
		synctest.Wait()

		// 3. Create immediate event trigger and emit signal that asks for an approval card.
		evTrig, err := store.Create(ctx, triggers.Trigger{
			Name: "alert", Prompt: "act", Kind: triggers.KindEvent, Connector: "hub", Enabled: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		trigRunner.OnSignal(ctx, "hub", "u://1", "critical")
		synctest.Wait()

		cancel()
		if err := <-agentDone; err != nil {
			t.Fatal(err)
		}
		if err := <-runnerDone; err != nil {
			t.Fatal(err)
		}

		list, err := store.List(t.Context())
		if err != nil || len(list) != 2 {
			t.Fatalf("triggers after run = (%+v, %v), want 2", list, err)
		}
		for _, tr := range list {
			if tr.ID == evTrig.ID && (tr.LastRunAt == nil || !tr.Enabled) {
				t.Fatalf("event trigger after fire = %+v; want Enabled=true and LastRunAt set", tr)
			}
			if tr.Name == "silent-check" && (tr.Enabled || tr.LastRunAt == nil) {
				t.Fatalf("one-shot trigger after fire = %+v; want Enabled=false and LastRunAt set", tr)
			}
		}

		calls := ch.Calls()
		if !slices.Contains(calls, "send 42: Reminder set.") {
			t.Fatalf("calls = %q; want Reminder set.", calls)
		}
		if !slices.ContainsFunc(calls, func(c string) bool {
			return strings.HasPrefix(c, "card 42:") && strings.Contains(c, "reboot_node") && strings.Contains(c, "Approval needed.")
		}) {
			t.Fatalf("calls = %q; want approval card on event trigger turn", calls)
		}
	})
}

type failingOwnerIdentity struct {
	identity.Identity
	err error
}

func (f failingOwnerIdentity) Owner(context.Context) (identity.User, []identity.Account, bool, error) {
	return identity.User{}, nil, false, f.err
}

type stubSpeech struct {
	speech.Speech
	err   error
	calls [][]float32
}

func (s *stubSpeech) SetOwnerVoiceprint(_ context.Context, emb []float32, _ float32) (bool, error) {
	s.calls = append(s.calls, slices.Clone(emb))
	if s.err != nil {
		return false, s.err
	}
	return len(emb) > 0, nil
}

func TestOwnerVoiceprintSyncAndStore(t *testing.T) {
	t.Parallel()
	sp := &stubSpeech{}
	id := identitytest.New()
	srv := &server{identity: id, log: slog.New(slog.DiscardHandler)}

	if fn := srv.syncOwnerVoiceprint(nil); fn != nil {
		t.Fatal("syncOwnerVoiceprint(nil) != nil")
	}
	if fn := (&server{}).syncOwnerVoiceprint(sp); fn != nil {
		t.Fatal("syncOwnerVoiceprint with nil identity != nil")
	}

	// Owner store before pairing.
	store := ownerVoiceprintStore{id: id}
	if got, err := store.OwnerVoiceprint(t.Context()); err != nil || len(got) != 0 {
		t.Fatalf("OwnerVoiceprint(unpaired) = (%v, %v), want empty nil", got, err)
	}
	if err := store.SaveOwnerVoiceprint(t.Context(), []byte{1, 2, 3, 4}); err == nil {
		t.Fatal("SaveOwnerVoiceprint(unpaired) expected error")
	}

	// Sync before owner exists is a no-op.
	syncFn := srv.syncOwnerVoiceprint(sp)
	syncFn(t.Context())
	if len(sp.calls) != 0 {
		t.Fatalf("SetOwnerVoiceprint calls(no owner) = %+v, want none", sp.calls)
	}

	// Owner lookup error on sync and store.
	boom := errors.New("db down")
	errSrv := &server{identity: failingOwnerIdentity{Identity: id, err: boom}, log: slog.New(slog.DiscardHandler)}
	errSrv.syncOwnerVoiceprint(sp)(t.Context())
	if len(sp.calls) != 0 {
		t.Fatalf("SetOwnerVoiceprint calls(owner error) = %+v, want none", sp.calls)
	}
	errStore := ownerVoiceprintStore{id: failingOwnerIdentity{Identity: id, err: boom}}
	if _, err := errStore.OwnerVoiceprint(t.Context()); !errors.Is(err, boom) {
		t.Fatalf("OwnerVoiceprint(err) = %v, want %v", err, boom)
	}
	if err := errStore.SaveOwnerVoiceprint(t.Context(), []byte{1, 2, 3, 4}); !errors.Is(err, boom) {
		t.Fatalf("SaveOwnerVoiceprint(err) = %v, want %v", err, boom)
	}

	// Pair owner without voiceprint: sync is a no-op.
	if err := id.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "1"}); err != nil {
		t.Fatal(err)
	}
	syncFn(t.Context())
	if len(sp.calls) != 0 {
		t.Fatalf("SetOwnerVoiceprint calls(empty) = %+v, want none", sp.calls)
	}

	// Malformed voiceprint bytes decode to empty: sync is a no-op.
	if err := store.SaveOwnerVoiceprint(t.Context(), []byte{1}); err != nil {
		t.Fatal(err)
	}
	syncFn(t.Context())
	if len(sp.calls) != 0 {
		t.Fatalf("SetOwnerVoiceprint calls(malformed) = %+v, want none", sp.calls)
	}

	// Valid stored voiceprint is synced to speech.
	wantEmb := []float32{0.25, -0.5, 0.75, 1}
	raw := speech.EncodeVoiceprint(wantEmb)
	if err := store.SaveOwnerVoiceprint(t.Context(), raw); err != nil {
		t.Fatalf("SaveOwnerVoiceprint: %v", err)
	}
	gotRaw, err := store.OwnerVoiceprint(t.Context())
	if err != nil || !slices.Equal(gotRaw, raw) {
		t.Fatalf("OwnerVoiceprint = (%v, %v), want %v", gotRaw, err, raw)
	}
	syncFn(t.Context())
	if len(sp.calls) != 1 || !slices.Equal(sp.calls[0], wantEmb) {
		t.Fatalf("SetOwnerVoiceprint calls = %+v, want [%v]", sp.calls, wantEmb)
	}

	// SetOwnerVoiceprint error during sync is logged without panicking.
	sp.err = boom
	syncFn(t.Context())
}

func TestServerResolveTriggerTargetAndFireTrigger(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	s := &server{log: slog.New(slog.DiscardHandler)}
	if _, _, err := s.resolveTriggerTarget(ctx, "", "Digest"); err == nil {
		t.Fatal("resolveTriggerTarget with nil agent succeeded, want error")
	}

	ch := channeltest.New("telegram")
	id := identitytest.New()
	if err := id.PairOwner(ctx, identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
		t.Fatal(err)
	}
	if err := id.PutChat(ctx, identity.ChatPolicy{
		Channel: "telegram", Address: "-1001", Kind: identity.ChatKindGroup, Status: identity.ChatStatusAllowed, Title: "Club",
	}); err != nil {
		t.Fatal(err)
	}
	if err := id.PutChat(ctx, identity.ChatPolicy{
		Channel: "telegram", Address: "-1001/topic/77", ParentAddress: "-1001", Kind: identity.ChatKindGroup, Status: identity.ChatStatusAllowed, Title: "Club / Digest",
	}); err != nil {
		t.Fatal(err)
	}
	j := journaltest.New()
	a, err := agent.New(agent.Parts{
		Log:        slog.New(slog.DiscardHandler),
		Engine:     enginetest.New(enginetest.Answer("ok")),
		EngineName: "native",
		Gate:       approval.NewGate(staticToolSource{}),
		Tools: func(src tools.Source) tools.Provider {
			return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) { return src.List(ctx) })
		},
		Journal:        j,
		Identity:       id,
		Allowlist:      id,
		Fits:           func(engine.Request) bool { return true },
		KeepTurns:      1,
		Version:        agent.Version{Name: "1.0.0", Notes: func(string) ([]agent.Note, error) { return nil, nil }},
		DefaultChannel: "telegram",
		Channels:       []channel.Channel{ch.Approvals()},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	s.agent = a

	gotCh, gotAddr, err := s.resolveTriggerTarget(ctx, "", "Digest")
	if err != nil || gotCh != "telegram" || gotAddr != "-1001/topic/77" {
		t.Fatalf("resolveTriggerTarget(Digest) = (%q, %q, %v); want (telegram, -1001/topic/77, nil)", gotCh, gotAddr, err)
	}
	if err := s.fireTrigger(ctx, "trig:1", triggers.Trigger{
		ID: "t1", Name: "digest", Channel: gotCh, Address: gotAddr, Prompt: "Post digest",
	}, "payload"); err != nil {
		t.Fatalf("fireTrigger() = %v", err)
	}
	events, err := j.Read(ctx, 0)
	if err != nil || len(events) != 1 || !strings.Contains(string(events[0].Data), `"group:telegram:-1001/topic/77"`) {
		t.Fatalf("journal events = (%+v, %v); want trigger event in group:telegram:-1001/topic/77", events, err)
	}
}
