// Package daemon is the machine-free application of duq nest: it connects to the core over loopback gRPC,
// signals readiness, answers Info, and executes engine switches and host commands resiliently across tunnel drops.
package daemon

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/cenkalti/backoff/v5"
	"github.com/jhump/grpctunnel"
	"github.com/jhump/grpctunnel/tunnelpb"
	"google.golang.org/grpc"
	grpcbackoff "google.golang.org/grpc/backoff"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	nestv1 "github.com/duq-ecosystem/duq/internal/gen/duq/nest/v1"
	"github.com/duq-ecosystem/duq/internal/nest"
	"github.com/duq-ecosystem/duq/internal/tunnel"
)

// ErrRefused is returned when the core rejects the nest key.
var ErrRefused = errors.New("the core refused the nest's key")

var errClosed = errors.New("the core closed the tunnel")

const tunnelDropGrace = 150 * time.Millisecond

// Config configures a nest daemon run.
type Config struct {
	Revision     string
	Log          *slog.Logger
	SwitchEngine func(ctx context.Context, engine string) error
	ExecCommand  func(ctx context.Context, req nest.ExecRequest) (nest.ExecResult, error)
	TellReady    func(ctx context.Context) error
	Browser      BrowserRunner
	Screen       ScreenRunner
	Files        FileStore
	DirLister    DirLister
}

type tunnelSession struct {
	mu     sync.Mutex
	closed chan struct{}
}

func (t *tunnelSession) open() chan struct{} {
	ch := make(chan struct{})
	t.mu.Lock()
	t.closed = ch
	t.mu.Unlock()
	return ch
}

func (t *tunnelSession) current() <-chan struct{} {
	t.mu.Lock()
	ch := t.closed
	t.mu.Unlock()
	return ch
}

type service struct {
	nestv1.UnimplementedNestServiceServer
	cfg          Config
	switchEngine func(engine string) error
	execCommand  func(rpcCtx context.Context, req nest.ExecRequest) (nest.ExecResult, error)
	stop         context.CancelCauseFunc
	ready        sync.Once
	accepted     atomic.Bool
}

func (s *service) Accepted(ctx context.Context, _ *nestv1.AcceptedRequest) (*nestv1.AcceptedResponse, error) {
	var err error
	s.ready.Do(func() {
		if s.cfg.TellReady != nil {
			err = s.cfg.TellReady(ctx)
		}
	})
	if err != nil {
		err = errors.Join(errors.New("readiness notification"), err)
		s.stop(err)
		return nil, err
	}
	s.accepted.Store(true)
	s.cfg.Log.Info("ready")
	return &nestv1.AcceptedResponse{}, nil
}

func (s *service) Info(_ context.Context, r *nestv1.InfoRequest) (*nestv1.InfoResponse, error) {
	s.cfg.Log.Info("info request", "request_id", r.GetRequestId())
	return &nestv1.InfoResponse{Version: s.cfg.Revision}, nil
}

func (s *service) SwitchEngine(_ context.Context, r *nestv1.SwitchEngineRequest) (*nestv1.SwitchEngineResponse, error) {
	s.cfg.Log.Info("engine switch request", "request_id", r.GetRequestId(), "engine", r.GetEngine())
	if err := s.switchEngine(r.GetEngine()); err != nil {
		s.cfg.Log.Error("engine not switched", "request_id", r.GetRequestId(), "engine", r.GetEngine(), "error", err)
		if st := status.FromContextError(err); st.Code() != codes.Unknown {
			return nil, st.Err()
		}
		return nil, err
	}
	s.cfg.Log.Info("engine switched", "request_id", r.GetRequestId(), "engine", r.GetEngine())
	return &nestv1.SwitchEngineResponse{}, nil
}

func (s *service) ExecCommand(ctx context.Context, r *nestv1.ExecCommandRequest) (*nestv1.ExecCommandResponse, error) {
	if s.cfg.ExecCommand == nil {
		return nil, status.Error(codes.Unimplemented, "exec command is not configured")
	}
	s.cfg.Log.Info("exec command request",
		"request_id", r.GetRequestId(),
		"workdir", r.GetWorkdir(),
		"timeout_seconds", r.GetTimeoutSeconds(),
		"background", r.GetBackground(),
	)
	res, err := s.execCommand(ctx, nest.ExecRequest{
		RequestID:      r.GetRequestId(),
		Command:        r.GetCommand(),
		Workdir:        r.GetWorkdir(),
		TimeoutSeconds: r.GetTimeoutSeconds(),
		Background:     r.GetBackground(),
	})
	if err != nil {
		s.cfg.Log.Error("exec command failed", "request_id", r.GetRequestId(), "error", err)
		if st := status.FromContextError(err); st.Code() != codes.Unknown {
			return nil, st.Err()
		}
		return nil, err
	}
	s.cfg.Log.Info("exec command finished", "request_id", r.GetRequestId(), "exit_code", res.ExitCode, "truncated", res.Truncated)
	return &nestv1.ExecCommandResponse{
		ExitCode:  res.ExitCode,
		Stdout:    res.Stdout,
		Stderr:    res.Stderr,
		Truncated: res.Truncated,
	}, nil
}

func runTunnelExec(
	runCtx, rpcCtx context.Context,
	tunnelClosed <-chan struct{},
	fn func(context.Context, nest.ExecRequest) (nest.ExecResult, error),
	req nest.ExecRequest,
) (nest.ExecResult, error) {
	execCtx, cancel := context.WithCancel(runCtx)
	defer cancel()
	done := make(chan struct{})
	defer close(done)
	go watchExecCancel(runCtx, rpcCtx, tunnelClosed, done, cancel)
	return fn(execCtx, req)
}

func watchExecCancel(
	runCtx, rpcCtx context.Context,
	tunnelClosed, done <-chan struct{},
	cancel context.CancelFunc,
) {
	select {
	case <-done:
		return
	case <-runCtx.Done():
		cancel()
		return
	case <-rpcCtx.Done():
	}
	graceCtx, graceCancel := context.WithTimeout(runCtx, tunnelDropGrace)
	defer graceCancel()
	select {
	case <-done:
	case <-tunnelClosed:
	case <-runCtx.Done():
		cancel()
	case <-graceCtx.Done():
		cancel()
	}
}

// Run serves NestService over a reverse tunnel to the core on conn until ctx ends or the core refuses the key.
func Run(ctx context.Context, conn grpc.ClientConnInterface, cfg Config, key nest.Key) error {
	ctx, stop := context.WithCancelCause(metadata.AppendToOutgoingContext(ctx, tunnel.KeyHeader, tunnel.KeyScheme+key.String()))
	defer stop(nil)
	var session tunnelSession
	served := &service{
		cfg:          cfg,
		switchEngine: func(engine string) error { return cfg.SwitchEngine(ctx, engine) },
		execCommand: func(rpcCtx context.Context, req nest.ExecRequest) (nest.ExecResult, error) {
			return runTunnelExec(ctx, rpcCtx, session.current(), cfg.ExecCommand, req)
		},
		stop: stop,
	}
	server := grpctunnel.NewReverseTunnelServer(tunnelpb.NewTunnelServiceClient(conn))
	nestv1.RegisterNestServiceServer(server, served)
	bcfg := grpcbackoff.DefaultConfig
	pauses := &backoff.ExponentialBackOff{
		InitialInterval: bcfg.BaseDelay, RandomizationFactor: bcfg.Jitter, Multiplier: bcfg.Multiplier, MaxInterval: bcfg.MaxDelay,
	}
	_, err := backoff.Retry(ctx, func() (bool, error) {
		closed := session.open()
		started, err := server.Serve(ctx, grpc.WaitForReady(true))
		close(closed)
		if status.Code(err) == codes.Unauthenticated {
			return started, backoff.Permanent(ErrRefused)
		}
		if served.accepted.Swap(false) {
			pauses.Reset()
		}
		if err == nil {
			return started, errClosed
		}
		return started, err
	}, backoff.WithBackOff(pauses), backoff.WithMaxElapsedTime(0),
		backoff.WithNotify(func(err error, _ time.Duration) { cfg.Log.Info("disconnected", "error", err) }))
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}
