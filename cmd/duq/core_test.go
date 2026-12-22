package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"google.golang.org/grpc/test/bufconn"

	channeladapter "github.com/duq-ecosystem/duq/internal/channel/adapter"
	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/programs"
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
	nodes *idle
	// asked is closed when the database is pinged after the start; pings counts the pings and closed the closings
	// of the database.
	asked         chan struct{}
	pings, closed atomic.Int32
}

// serving returns listening whose listeners stay open and whose engine cannot be reached: the first listener the
// core opens is the one of HTTP, the second the one of the nodes.
func serving(t *testing.T) *served {
	t.Helper()
	s := &served{
		open: listening(t), http: bufconn.Listen(1 << 10),
		nodes: &idle{broken: make(chan error, 1), closed: make(chan struct{})}, asked: make(chan struct{}),
	}
	listeners := make(chan net.Listener, 2)
	listeners <- s.http
	listeners <- s.nodes
	s.open.listen = func(context.Context, string) (net.Listener, error) { return <-listeners, nil }
	s.open.engineDial = func(context.Context, string) (net.Conn, error) { return nil, errors.New("no engine") }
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
	open.channels = func(string, http.RoundTripper) (channeladapter.Adapter, error) {
		return channeladapter.Adapter{New: func(func(string) (string, bool), string, *slog.Logger) (channeladapter.Checked, error) {
			return ch, nil
		}}, nil
	}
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
	listeners := make(chan net.Listener, 1)
	listeners <- first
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
	select {
	case <-first.closed:
	default:
		t.Error("the listener of HTTP is open after the refusal of the second; want it closed")
	}
}
