// Package node is the application of a node: the service NodeService it serves to the core, and the tunnel it opens
// to the core to serve it on, opened again after each end.
package node

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jhump/grpctunnel"
	"github.com/jhump/grpctunnel/tunnelpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
)

// Installation is the installation of Duq the node belongs to.
type Installation interface {
	// Switch switches the engine of the installation to engine.
	Switch(ctx context.Context, engine string) error
}

// Readiness is the service manager the node runs under.
type Readiness interface {
	// Ready tells the service manager that the node is ready.
	Ready(ctx context.Context) error
}

// ErrRefused is the end of a node whose name or key the core does not accept.
var ErrRefused = errors.New("the core refused the node's key")

// Service is what the node answers and does at the core's request.
type Service struct {
	nodev1.UnimplementedNodeServiceServer

	name, revision string
	log            *slog.Logger
	installation   Installation
	readiness      Readiness

	// ready sends the readiness once, at the first accepted tunnel.
	ready sync.Once
	// accepted is set when the core accepts a tunnel, and cleared by Run when the tunnel ends.
	accepted atomic.Bool
	// stop ends the node's Run with its cause.
	stop context.CancelCauseFunc
}

// NewService returns the service of the node name of the build revision, which logs to log.
func NewService(name, revision string, log *slog.Logger, installation Installation, readiness Readiness) *Service {
	return &Service{name: name, revision: revision, log: log, installation: installation, readiness: readiness}
}

// Accepted sends the readiness at the first accepted tunnel and logs ready; a failed readiness stops the node.
func (s *Service) Accepted(ctx context.Context, _ *nodev1.AcceptedRequest) (*nodev1.AcceptedResponse, error) {
	var err error
	s.ready.Do(func() { err = s.readiness.Ready(ctx) })
	if err != nil {
		err = fmt.Errorf("readiness notification: %w", err)
		s.stop(err)
		return nil, err
	}
	s.accepted.Store(true)
	s.log.Info("ready", "name", s.name)
	return &nodev1.AcceptedResponse{}, nil
}

// Info answers with the node's name and build revision.
func (s *Service) Info(_ context.Context, r *nodev1.InfoRequest) (*nodev1.InfoResponse, error) {
	s.log.Info("info request", "request_id", r.GetRequestId())
	return &nodev1.InfoResponse{Name: s.name, Version: s.revision}, nil
}

// SwitchEngine switches the engine of the node's installation; its failure is the switch's.
func (s *Service) SwitchEngine(ctx context.Context, r *nodev1.SwitchEngineRequest) (*nodev1.SwitchEngineResponse, error) {
	s.log.Info("engine switch request", "request_id", r.GetRequestId(), "engine", r.GetEngine())
	if err := s.installation.Switch(ctx, r.GetEngine()); err != nil {
		return nil, err
	}
	return &nodev1.SwitchEngineResponse{}, nil
}

// Run serves service over a reverse tunnel opened to the core on conn with the node's name and key until ctx ends,
// and opens it again after a pause when it ends. It returns ErrRefused when the core refuses the key, the failure of
// the readiness, and nil when ctx ends.
func Run(ctx context.Context, conn grpc.ClientConnInterface, service *Service, key string) error {
	ctx, service.stop = context.WithCancelCause(ctx)
	defer service.stop(nil)
	server := grpctunnel.NewReverseTunnelServer(tunnelpb.NewTunnelServiceClient(conn))
	nodev1.RegisterNodeServiceServer(server, service)
	ctx = metadata.AppendToOutgoingContext(ctx, "duq-node-name", service.name, "authorization", "Bearer "+key)
	for retries := 0; ; retries++ {
		_, err := server.Serve(ctx, grpc.WaitForReady(true))
		if status.Code(err) == codes.Unauthenticated {
			return ErrRefused
		}
		if ctx.Err() == nil {
			service.log.Info("disconnected", "error", err)
			if service.accepted.Swap(false) {
				retries = 0
			}
			pause(ctx, retries)
		}
		if cause := context.Cause(ctx); cause != nil {
			if errors.Is(cause, context.Canceled) {
				return nil
			}
			return cause
		}
	}
}

// pause waits before the next tunnel as gRPC's connection backoff of backoff.DefaultConfig waits after retries
// failed attempts: BaseDelay grown by Multiplier for each retry up to MaxDelay, spread by Jitter, or until ctx ends.
func pause(ctx context.Context, retries int) {
	cfg := backoff.DefaultConfig
	delay := float64(cfg.BaseDelay)
	for range retries {
		delay = min(delay*cfg.Multiplier, float64(cfg.MaxDelay))
	}
	delay *= 1 + cfg.Jitter*(rand.Float64()*2-1) //nolint:gosec // G404: the spread of a pause needs no secret randomness.
	timer := time.NewTimer(time.Duration(delay)) //nolint:forbidigo // the pause of node-link D-4: gRPC's backoff between streams.
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
	}
}
