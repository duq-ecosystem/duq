// Package link is the core's side of the reverse tunnel opened by the server's nest daemon.
package link

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"strings"
	"sync"

	"github.com/jhump/grpctunnel"
	"github.com/jhump/grpctunnel/tunnelpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	nestv1 "github.com/duq-ecosystem/duq/internal/gen/duq/nest/v1"
	"github.com/duq-ecosystem/duq/internal/nest"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/tunnel"
)

var errRefused = status.Error(codes.Unauthenticated, "the nest's key is refused")

// Link accepts the reverse tunnel of the server's nest daemon and implements nest.Nest.
type Link struct {
	keys    secrets.Store
	log     *slog.Logger
	tunnels *grpctunnel.TunnelServiceHandler

	mu      sync.RWMutex
	version string

	connectMu sync.Mutex
	nextSubID uint64
	onConnect map[uint64]func()
}

var _ nest.Nest = (*Link)(nil)

// New returns a Link that authenticates the nest against secrets.Nest() in keys.
func New(keys secrets.Store, log *slog.Logger) *Link {
	return newLink(keys, log, nil)
}

func newLink(keys secrets.Store, log *slog.Logger, closed func(grpctunnel.TunnelChannel)) *Link {
	l := &Link{keys: keys, log: log}
	l.tunnels = grpctunnel.NewTunnelServiceHandler(grpctunnel.TunnelServiceHandlerOptions{
		AffinityKey:         func(grpctunnel.TunnelChannel) any { return "nest" },
		OnReverseTunnelOpen: l.accept,
		OnReverseTunnelClose: func(ch grpctunnel.TunnelChannel) {
			l.mu.Lock()
			l.version = ""
			l.mu.Unlock()
			if closed != nil {
				closed(ch)
			}
		},
	})
	return l
}

// Service returns the gRPC service descriptor and handler for grpctunnel.TunnelService.
func (l *Link) Service() (*grpc.ServiceDesc, any) {
	return &tunnelpb.TunnelService_ServiceDesc, l.tunnels.Service()
}

// Status reports whether the nest currently has an open reverse tunnel and its last reported version.
func (l *Link) Status() (bool, string) {
	tunnels := l.tunnels.AllReverseTunnels()
	if len(tunnels) == 0 {
		return false, ""
	}
	l.mu.RLock()
	ver := l.version
	l.mu.RUnlock()
	return true, ver
}

func (l *Link) accept(ch grpctunnel.TunnelChannel) {
	for _, older := range l.tunnels.AllReverseTunnels() {
		if older != ch {
			older.Close()
		}
	}
	client := nestv1.NewNestServiceClient(ch)
	if _, err := client.Accepted(ch.Context(), &nestv1.AcceptedRequest{}); err != nil {
		l.log.Error("nest not accepted", "error", err)
		ch.Close()
		return
	}
	info, err := client.Info(ch.Context(), &nestv1.InfoRequest{})
	if err != nil {
		l.log.Warn("nest info failed on accept", "error", err)
	} else {
		l.mu.Lock()
		l.version = info.GetVersion()
		l.mu.Unlock()
	}
	l.notifyConnect()
}

// OnConnect registers fn to run whenever a nest reverse tunnel is accepted and returns an unsubscribe function.
func (l *Link) OnConnect(fn func()) func() {
	if fn == nil {
		return func() {}
	}
	l.connectMu.Lock()
	l.nextSubID++
	id := l.nextSubID
	if l.onConnect == nil {
		l.onConnect = make(map[uint64]func())
	}
	l.onConnect[id] = fn
	l.connectMu.Unlock()
	return func() {
		l.connectMu.Lock()
		delete(l.onConnect, id)
		l.connectMu.Unlock()
	}
}

func (l *Link) notifyConnect() {
	l.connectMu.Lock()
	subs := make([]func(), 0, len(l.onConnect))
	for _, fn := range l.onConnect {
		subs = append(subs, fn)
	}
	l.connectMu.Unlock()
	for _, fn := range subs {
		fn()
	}
}

// Version asks the connected nest daemon for its build revision.
func (l *Link) Version(ctx context.Context, requestID string) (string, error) {
	client, err := l.client(ctx)
	if err != nil {
		return "", err
	}
	info, err := client.Info(ctx, &nestv1.InfoRequest{RequestId: requestID})
	if err != nil {
		return "", answered(ctx, err)
	}
	return info.GetVersion(), nil
}

// SwitchEngine asks the connected nest daemon to switch the server's engine.
func (l *Link) SwitchEngine(ctx context.Context, requestID, engine string) error {
	client, err := l.client(ctx)
	if err != nil {
		return err
	}
	if _, err := client.SwitchEngine(ctx, &nestv1.SwitchEngineRequest{RequestId: requestID, Engine: engine}); err != nil {
		return answered(ctx, err)
	}
	return nil
}

// ExecCommand asks the connected nest daemon to run a bounded shell command on the server host.
func (l *Link) ExecCommand(ctx context.Context, req nest.ExecRequest) (nest.ExecResult, error) {
	client, err := l.client(ctx)
	if err != nil {
		return nest.ExecResult{}, err
	}
	resp, err := client.ExecCommand(ctx, &nestv1.ExecCommandRequest{
		RequestId:      req.RequestID,
		Command:        req.Command,
		Workdir:        req.Workdir,
		TimeoutSeconds: req.TimeoutSeconds,
		Background:     req.Background,
	})
	if err != nil {
		return nest.ExecResult{}, answered(ctx, err)
	}
	return nest.ExecResult{
		ExitCode:  resp.GetExitCode(),
		Stdout:    resp.GetStdout(),
		Stderr:    resp.GetStderr(),
		Truncated: resp.GetTruncated(),
	}, nil
}

func (l *Link) client(ctx context.Context) (nestv1.NestServiceClient, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	tunnels := l.tunnels.AllReverseTunnels()
	if len(tunnels) == 0 {
		return nil, nest.ErrNotConnected
	}
	return nestv1.NewNestServiceClient(tunnels[0]), nil
}

func answered(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	s, ok := status.FromError(err)
	if !ok {
		return err
	}
	if s.Code() == codes.Unavailable || s.Code() == codes.Canceled {
		return nest.ErrNotConnected
	}
	return &nest.RemoteError{Cause: s.Message()}
}

// Authenticate is a gRPC stream interceptor verifying the bearer key against secrets.Nest().
func (l *Link) Authenticate(srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	raw, ok := strings.CutPrefix(headerValue(ss.Context(), tunnel.KeyHeader), tunnel.KeyScheme)
	if !ok {
		return errRefused
	}
	key, err := nest.ParseKey(raw)
	if err != nil {
		return errRefused
	}
	want, err := l.keys.Get(ss.Context(), secrets.Nest())
	if errors.Is(err, secrets.ErrNotFound) {
		return errRefused
	}
	if err != nil {
		return err
	}
	if subtle.ConstantTimeCompare([]byte(key.Hash()), []byte(want)) != 1 {
		return errRefused
	}
	return handler(srv, ss)
}

func headerValue(ctx context.Context, key string) string {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ""
	}
	vals := md.Get(key)
	if len(vals) == 0 {
		return ""
	}
	return vals[0]
}
