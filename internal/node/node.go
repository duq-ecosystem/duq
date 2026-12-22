// Package node is the application of a node: the service NodeService it serves to the core, and the tunnel it opens
// to the core to serve it on, opened again after each end.
package node

import (
	"context"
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

// errClosed is the end of a tunnel the core closed.
var errClosed = errors.New("the core closed the tunnel")

// Service is what the node answers and does at the core's request.
type Service struct {
	nodev1.UnimplementedNodeServiceServer

	name         nodes.Name
	revision     string
	log          *slog.Logger
	installation Installation
	readiness    Readiness

	// ready sends the readiness once, at the first accepted tunnel.
	ready sync.Once
	// accepted is set when the core accepts a tunnel, and cleared by Run when the tunnel ends.
	accepted atomic.Bool
	// stop ends the context of the node's Run with its cause; Run sets it before it opens a tunnel.
	stop context.CancelCauseFunc
}

// NewService returns the service of the node name of the build revision, which logs to log.
func NewService(name nodes.Name, revision string, log *slog.Logger, installation Installation, readiness Readiness) *Service {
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
	s.log.Info("ready", "name", s.name.String())
	return &nodev1.AcceptedResponse{}, nil
}

// Info answers with the node's name and build revision.
func (s *Service) Info(_ context.Context, r *nodev1.InfoRequest) (*nodev1.InfoResponse, error) {
	s.log.Info("info request", "request_id", r.GetRequestId())
	return &nodev1.InfoResponse{Name: s.name.String(), Version: s.revision}, nil
}

// SwitchEngine switches the engine of the node's installation; its failure is the switch's.
func (s *Service) SwitchEngine(ctx context.Context, r *nodev1.SwitchEngineRequest) (*nodev1.SwitchEngineResponse, error) {
	s.log.Info("engine switch request", "request_id", r.GetRequestId(), "engine", r.GetEngine())
	if err := s.installation.Switch(ctx, r.GetEngine()); err != nil {
		return nil, err
	}
	return &nodev1.SwitchEngineResponse{}, nil
}

// Run serves service over a reverse tunnel opened to the core on conn with the node's name and key, until ctx ends,
// and opens it again after the pause of gRPC's connection backoff, backoff.DefaultConfig, counted again from its first
// after an accepted tunnel. It returns ErrRefused when the core refuses the key, the failure of the readiness, and nil
// when ctx is canceled.
func Run(ctx context.Context, conn grpc.ClientConnInterface, service *Service, key nodes.Key) error {
	ctx, stop := context.WithCancelCause(
		metadata.AppendToOutgoingContext(ctx, tunnel.NameHeader, service.name.String(), tunnel.KeyHeader, tunnel.KeyScheme+key.Text()))
	defer stop(nil)
	service.stop = stop
	server := grpctunnel.NewReverseTunnelServer(tunnelpb.NewTunnelServiceClient(conn))
	nodev1.RegisterNodeServiceServer(server, service)
	cfg := grpcbackoff.DefaultConfig
	pauses := &backoff.ExponentialBackOff{
		InitialInterval: cfg.BaseDelay, RandomizationFactor: cfg.Jitter, Multiplier: cfg.Multiplier, MaxInterval: cfg.MaxDelay,
	}
	_, err := backoff.Retry(ctx, func() (bool, error) {
		started, err := server.Serve(ctx, grpc.WaitForReady(true))
		if status.Code(err) == codes.Unauthenticated {
			return started, backoff.Permanent(ErrRefused)
		}
		if service.accepted.Swap(false) {
			pauses.Reset()
		}
		if err == nil {
			return started, errClosed
		}
		return started, err
	}, backoff.WithBackOff(pauses), backoff.WithMaxElapsedTime(0),
		backoff.WithNotify(func(err error, _ time.Duration) { service.log.Info("disconnected", "error", err) }))
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}
