package link

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"strings"
	"testing"

	"github.com/jhump/grpctunnel"
	"github.com/jhump/grpctunnel/tunnelpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	nestv1 "github.com/duq-ecosystem/duq/internal/gen/duq/nest/v1"
	"github.com/duq-ecosystem/duq/internal/nest"
	"github.com/duq-ecosystem/duq/internal/nest/nesttest"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
	"github.com/duq-ecosystem/duq/internal/tunnel"
)

type peerService struct {
	nestv1.UnimplementedNestServiceServer
	peer      nesttest.Peer
	accepted  chan struct{}
	switched  func(ctx context.Context) error
	lastExec  *nestv1.ExecCommandRequest
	acceptErr error
}

func (p *peerService) Accepted(context.Context, *nestv1.AcceptedRequest) (*nestv1.AcceptedResponse, error) {
	if p.accepted != nil {
		select {
		case <-p.accepted:
		default:
			close(p.accepted)
		}
	}
	if p.acceptErr != nil {
		return nil, p.acceptErr
	}
	return &nestv1.AcceptedResponse{}, nil
}

func (p *peerService) Info(context.Context, *nestv1.InfoRequest) (*nestv1.InfoResponse, error) {
	if p.peer.Cause != "" {
		return nil, errors.New(p.peer.Cause)
	}
	return &nestv1.InfoResponse{Version: p.peer.Version}, nil
}

func (p *peerService) SwitchEngine(ctx context.Context, _ *nestv1.SwitchEngineRequest) (*nestv1.SwitchEngineResponse, error) {
	if p.switched != nil {
		return &nestv1.SwitchEngineResponse{}, p.switched(ctx)
	}
	if p.peer.Cause != "" {
		return nil, errors.New(p.peer.Cause)
	}
	return &nestv1.SwitchEngineResponse{}, nil
}

func (p *peerService) ExecCommand(_ context.Context, r *nestv1.ExecCommandRequest) (*nestv1.ExecCommandResponse, error) {
	p.lastExec = r
	if p.peer.Cause != "" {
		return nil, errors.New(p.peer.Cause)
	}
	if !r.GetBackground() && p.peer.ExecResult.ExitCode == 3 {
		return nil, errors.New("background field was not forwarded over link")
	}
	return &nestv1.ExecCommandResponse{
		ExitCode:  p.peer.ExecResult.ExitCode,
		Stdout:    p.peer.ExecResult.Stdout,
		Stderr:    p.peer.ExecResult.Stderr,
		Truncated: p.peer.ExecResult.Truncated,
	}, nil
}

func startServer(t *testing.T, keys secrets.Store, closed func(grpctunnel.TunnelChannel)) (*Link, *grpc.ClientConn) {
	t.Helper()
	l := newLink(keys, slog.New(slog.DiscardHandler), closed)
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer(grpc.StreamInterceptor(l.Authenticate))
	srv.RegisterService(l.Service())
	go func() {
		if err := srv.Serve(lis); err != nil {
			t.Log(err)
		}
	}()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///buf",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	})
	return l, conn
}

// Pipeline: A switch asked of a name without a node is not connected.
func TestNestContract(t *testing.T) {
	t.Parallel()
	key, err := nest.ParseKey(strings.Repeat("a1", 32))
	if err != nil {
		t.Fatal(err)
	}
	nesttest.Contract(t,
		func(t *testing.T, p nesttest.Peer) nest.Nest {
			t.Helper()
			keys := secretstest.New()
			if err := keys.Put(t.Context(), secrets.Nest(), key.Hash()); err != nil {
				t.Fatal(err)
			}
			l, conn := startServer(t, keys, nil)
			accepted := make(chan struct{})
			srv := grpctunnel.NewReverseTunnelServer(tunnelpb.NewTunnelServiceClient(conn))
			nestv1.RegisterNestServiceServer(srv, &peerService{peer: p, accepted: accepted})
			ctx := metadata.AppendToOutgoingContext(t.Context(), tunnel.KeyHeader, tunnel.KeyScheme+key.String())
			go srv.Serve(ctx) //nolint:errcheck // stopped when test context ends
			<-accepted
			return l
		},
		func(t *testing.T) nest.Nest {
			t.Helper()
			return New(secretstest.New(), slog.New(slog.DiscardHandler))
		},
	)
}

// Pipeline: A switch that waits when the stream ends fails as disconnected.
func TestSwitchThatWaitsWhenStreamEndsFailsAsDisconnected(t *testing.T) {
	t.Parallel()
	key, err := nest.ParseKey(strings.Repeat("b2", 32))
	if err != nil {
		t.Fatal(err)
	}
	keys := secretstest.New()
	if err := keys.Put(t.Context(), secrets.Nest(), key.Hash()); err != nil {
		t.Fatal(err)
	}
	closed := make(chan struct{})
	l, conn := startServer(t, keys, func(grpctunnel.TunnelChannel) { close(closed) })
	accepted := make(chan struct{})
	switching := make(chan struct{})
	srv := grpctunnel.NewReverseTunnelServer(tunnelpb.NewTunnelServiceClient(conn))
	nestv1.RegisterNestServiceServer(srv, &peerService{
		accepted: accepted,
		switched: func(ctx context.Context) error {
			close(switching)
			<-ctx.Done()
			return status.FromContextError(ctx.Err()).Err()
		},
	})
	ctx, cancel := context.WithCancel(metadata.AppendToOutgoingContext(t.Context(), tunnel.KeyHeader, tunnel.KeyScheme+key.String()))
	go srv.Serve(ctx) //nolint:errcheck // stopped when test context ends
	<-accepted

	if ok, _ := l.Status(); !ok {
		t.Fatal("Status() = false, want true while connected")
	}

	errCh := make(chan error, 1)
	go func() { errCh <- l.SwitchEngine(t.Context(), "req-1", "native") }()
	<-switching
	cancel()
	<-closed
	if err := <-errCh; !errors.Is(err, nest.ErrNotConnected) {
		t.Fatalf("SwitchEngine() on closed stream = %v, want ErrNotConnected", err)
	}
	if ok, ver := l.Status(); ok || ver != "" {
		t.Fatalf("Status() after disconnect = (%t, %q), want (false, \"\")", ok, ver)
	}
}

func TestLinkAuthRefusals(t *testing.T) {
	t.Parallel()
	key, err := nest.ParseKey(strings.Repeat("c3", 32))
	if err != nil {
		t.Fatal(err)
	}
	keys := secretstest.New()
	if err := keys.Put(t.Context(), secrets.Nest(), key.Hash()); err != nil {
		t.Fatal(err)
	}
	l, conn := startServer(t, keys, nil)
	if ok, _ := l.Status(); ok {
		t.Fatal("Status() = true before connect")
	}
	if _, err := l.Version(t.Context(), "r0"); !errors.Is(err, nest.ErrNotConnected) {
		t.Fatalf("Version disconnected = %v, want ErrNotConnected", err)
	}
	for _, hdr := range []string{"", "Basic abc", tunnel.KeyScheme + "bad", tunnel.KeyScheme + strings.Repeat("00", 32)} {
		srv := grpctunnel.NewReverseTunnelServer(tunnelpb.NewTunnelServiceClient(conn))
		nestv1.RegisterNestServiceServer(srv, &peerService{peer: nesttest.Peer{Version: "R"}})
		ctx := t.Context()
		if hdr != "" {
			ctx = metadata.AppendToOutgoingContext(ctx, tunnel.KeyHeader, hdr)
		}
		if _, err := srv.Serve(ctx); err == nil {
			t.Fatalf("expected error for key header %q", hdr)
		}
	}
}
