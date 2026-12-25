// Package node is the application of a node: the service NodeService it serves to the core, and the tunnel it opens
// to the core to serve it on, opened again after each end.
package node

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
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

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/tunnel"
)

// ErrRefused is the end of a node whose name or key the core does not accept.
var ErrRefused = errors.New("the core refused the node's key")

// errClosed is the end of a tunnel the core closed.
var errClosed = errors.New("the core closed the tunnel")

// Node is what a node is built from.
type Node struct {
	Name nodes.Name
	// Title is an optional human-readable display name for this node.
	Title string
	// Revision is the build revision of the node's program.
	Revision string
	Log      *slog.Logger
	// SwitchEngine switches the engine of the installation of Duq the node belongs to.
	SwitchEngine func(ctx context.Context, engine string) error
	// TellReady tells the service manager the node runs under that the node is ready.
	TellReady func(ctx context.Context) error
	// ReplaceExecutable atomically replaces the running node binary on disk during an upgrade.
	ReplaceExecutable func(data []byte) error
	// ReleaseKey is the public key an upgrade must be signed with.
	ReleaseKey ed25519.PublicKey
	// Voice configures native device audio and wake-word streaming when non-nil.
	Voice *Voice
}

// service is what the node answers and does at the core's request, for as long as the node runs.
type service struct {
	nodev1.UnimplementedNodeServiceServer

	node Node
	conn grpc.ClientConnInterface
	key  nodes.Key
	// switchEngine switches the engine in the context of the node's Run, which outlives the request that asks.
	switchEngine func(engine string) error
	// stop ends the context of the node's Run with its cause.
	stop context.CancelCauseFunc
	// ready sends the readiness once, at the first accepted tunnel.
	ready sync.Once
	// accepted is set when the core accepts a tunnel, and cleared by Run when the tunnel ends.
	accepted atomic.Bool
	// upgraded is set when Upgrade replaces the executable and awaits core disconnect.
	upgraded atomic.Bool
}

// Accepted sends the readiness at the first accepted tunnel and logs ready; a failed readiness stops the node.
func (s *service) Accepted(ctx context.Context, _ *nodev1.AcceptedRequest) (*nodev1.AcceptedResponse, error) {
	var err error
	s.ready.Do(func() { err = s.node.TellReady(ctx) })
	if err != nil {
		err = fmt.Errorf("readiness notification: %w", err)
		s.stop(err)
		return nil, err
	}
	s.accepted.Store(true)
	s.node.Log.Info("ready", "name", s.node.Name.String())
	return &nodev1.AcceptedResponse{}, nil
}

// Info answers with the node's name, build revision, and audio capabilities.
func (s *service) Info(_ context.Context, r *nodev1.InfoRequest) (*nodev1.InfoResponse, error) {
	s.node.Log.Info("info request", "request_id", r.GetRequestId())
	resp := &nodev1.InfoResponse{Name: s.node.Name.String(), Title: s.node.Title, Version: s.node.Revision}
	if s.node.Voice != nil {
		resp.AudioIn = true
		resp.AudioOut = true
		resp.WakeWord = s.node.Voice.Wake != nil
	}
	return resp, nil
}

// SwitchEngine switches the engine of the node's installation for as long as the node runs, whatever becomes of the
// request: the switch ends the core that asks, and its tunnel with it. It logs how the switch ended, which a core
// that ended is not answered; the failure of the switch is the answer's.
func (s *service) SwitchEngine(_ context.Context, r *nodev1.SwitchEngineRequest) (*nodev1.SwitchEngineResponse, error) {
	s.node.Log.Info("engine switch request", "request_id", r.GetRequestId(), "engine", r.GetEngine())
	if err := s.switchEngine(r.GetEngine()); err != nil {
		s.node.Log.Error("engine not switched", "request_id", r.GetRequestId(), "engine", r.GetEngine(), "error", err)
		return nil, err
	}
	s.node.Log.Info("engine switched", "request_id", r.GetRequestId(), "engine", r.GetEngine())
	return &nodev1.SwitchEngineResponse{}, nil
}

// Run serves the node n over a reverse tunnel opened to the core on conn with the node's name and key, until ctx ends,
// and opens it again after the pause of gRPC's connection backoff, backoff.DefaultConfig, counted again from its first
// after an accepted tunnel. It returns ErrRefused when the core refuses the key, the failure of the readiness, and nil
// when ctx is canceled.
func Run(ctx context.Context, conn grpc.ClientConnInterface, n Node, key nodes.Key) error {
	ctx, stop := context.WithCancelCause(
		metadata.AppendToOutgoingContext(ctx, tunnel.NameHeader, n.Name.String(), tunnel.KeyHeader, tunnel.KeyScheme+key.Text()))
	defer stop(nil)
	served := &service{
		node: n, conn: conn, key: key,
		switchEngine: func(engine string) error { return n.SwitchEngine(ctx, engine) },
		stop:         stop,
	}
	server := grpctunnel.NewReverseTunnelServer(tunnelpb.NewTunnelServiceClient(conn))
	nodev1.RegisterNodeServiceServer(server, served)
	if n.Voice != nil {
		vs := newVoiceSession(n.Name.String(), n.Voice)
		go func() {
			if err := vs.run(ctx, conn); err != nil {
				stop(err)
			}
		}()
	}
	cfg := grpcbackoff.DefaultConfig
	pauses := &backoff.ExponentialBackOff{
		InitialInterval: cfg.BaseDelay, RandomizationFactor: cfg.Jitter, Multiplier: cfg.Multiplier, MaxInterval: cfg.MaxDelay,
	}
	_, err := backoff.Retry(ctx, func() (bool, error) {
		started, err := server.Serve(ctx, grpc.WaitForReady(true))
		if served.upgraded.Load() {
			return started, backoff.Permanent(errUpgraded)
		}
		if status.Code(err) == codes.Unimplemented && n.Voice != nil {
			<-ctx.Done()
			return started, ctx.Err()
		}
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
		backoff.WithNotify(func(err error, _ time.Duration) { n.Log.Info("disconnected", "error", err) }))
	if errors.Is(err, context.Canceled) || errors.Is(err, errUpgraded) {
		return nil
	}
	return err
}
