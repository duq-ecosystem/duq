package link

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"sync"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	voicev1 "github.com/duq-ecosystem/duq/internal/gen/duq/voice/v1"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
	"github.com/duq-ecosystem/duq/internal/tunnel"
)

type fakeVoiceServer struct {
	voicev1.UnimplementedVoiceServiceServer
	mu       sync.Mutex
	received []*voicev1.AudioUp
}

func (f *fakeVoiceServer) Stream(stream grpc.BidiStreamingServer[voicev1.AudioUp, voicev1.AudioDown]) error {
	for {
		up, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		f.mu.Lock()
		f.received = append(f.received, up)
		f.mu.Unlock()
		if err := stream.Send(&voicev1.AudioDown{
			Node:    up.GetNode(),
			Epoch:   up.GetEpoch(),
			Seq:     up.GetSeq(),
			Control: voicev1.Control_CONTROL_START_MIC,
		}); err != nil {
			return err
		}
	}
}

// Pipeline: NodeVoiceService overwrites spoofed node name before forwarding to P-7
func TestNodeVoiceServiceOverwritesSpoofedNode(t *testing.T) {
	t.Parallel()
	key, err := nodes.ParseKey(alphaKey)
	if err != nil {
		t.Fatal(err)
	}
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Node("alpha"), key.Hash()); err != nil {
		t.Fatal(err)
	}

	// Start fake P-7 VoiceService over bufconn.
	voiceSrv := &fakeVoiceServer{}
	p7 := grpc.NewServer()
	voicev1.RegisterVoiceServiceServer(p7, voiceSrv)
	p7Lis := bufconn.Listen(1 << 20)
	go func() {
		if err := p7.Serve(p7Lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(p7.Stop)

	p7Conn, err := grpc.NewClient("passthrough:///p7",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return p7Lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := p7Conn.Close(); err != nil {
			t.Error(err)
		}
	})

	l := New(store, slog.New(slog.DiscardHandler), WithVoiceClient(voicev1.NewVoiceServiceClient(p7Conn)))
	p1 := grpc.NewServer(grpc.StreamInterceptor(l.Authenticate))
	nodev1.RegisterNodeVoiceServiceServer(p1, l)
	p1Lis := bufconn.Listen(1 << 20)
	go func() {
		if err := p1.Serve(p1Lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(p1.Stop)

	p1Conn, err := grpc.NewClient("passthrough:///p1",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return p1Lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := p1Conn.Close(); err != nil {
			t.Error(err)
		}
	})

	client := nodev1.NewNodeVoiceServiceClient(p1Conn)

	// Unauthenticated stream is rejected.
	badStream, err := client.Stream(t.Context())
	if err == nil {
		_, err = badStream.Recv()
	}
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("unauthenticated Stream = %v (code %v), want Unauthenticated", err, status.Code(err))
	}

	// Authenticated stream overwrites spoofed node name.
	ctx := metadata.AppendToOutgoingContext(t.Context(),
		tunnel.NameHeader, "alpha",
		tunnel.KeyHeader, tunnel.KeyScheme+alphaKey,
	)
	stream, err := client.Stream(ctx)
	if err != nil {
		t.Fatalf("Stream() error = %v", err)
	}
	if err := stream.Send(&voicev1.AudioUp{Node: "spoofed", Epoch: 1, Seq: 7, OpusFrame: []byte{1, 2, 3}}); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	down, err := stream.Recv()
	if err != nil {
		t.Fatalf("Recv() error = %v", err)
	}
	if err := stream.CloseSend(); err != nil {
		t.Fatalf("CloseSend() error = %v", err)
	}
	if down.GetNode() != "alpha" {
		t.Fatalf("down.Node = %q, want %q", down.GetNode(), "alpha")
	}

	voiceSrv.mu.Lock()
	defer voiceSrv.mu.Unlock()
	if len(voiceSrv.received) != 1 || voiceSrv.received[0].GetNode() != "alpha" {
		t.Fatalf("P-7 received = %+v, want single frame with Node=%q", voiceSrv.received, "alpha")
	}
}

func TestNodeVoiceServiceWithoutVoiceClient(t *testing.T) {
	t.Parallel()
	key, err := nodes.ParseKey(alphaKey)
	if err != nil {
		t.Fatal(err)
	}
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Node("alpha"), key.Hash()); err != nil {
		t.Fatal(err)
	}

	l := New(store, slog.New(slog.DiscardHandler))
	p1 := grpc.NewServer(grpc.StreamInterceptor(l.Authenticate))
	nodev1.RegisterNodeVoiceServiceServer(p1, l)
	p1Lis := bufconn.Listen(1 << 20)
	go func() {
		if err := p1.Serve(p1Lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(p1.Stop)

	p1Conn, err := grpc.NewClient("passthrough:///p1-novoice",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return p1Lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := p1Conn.Close(); err != nil {
			t.Error(err)
		}
	})

	ctx := metadata.AppendToOutgoingContext(t.Context(),
		tunnel.NameHeader, "alpha",
		tunnel.KeyHeader, tunnel.KeyScheme+alphaKey,
	)
	stream, err := nodev1.NewNodeVoiceServiceClient(p1Conn).Stream(ctx)
	if err == nil {
		_, err = stream.Recv()
	}
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("Stream without voiceClient = %v (code %v), want Unavailable", err, status.Code(err))
	}
}

type closeAfterFirstVoiceServer struct {
	voicev1.UnimplementedVoiceServiceServer
	received chan struct{}
}

func (s *closeAfterFirstVoiceServer) Stream(stream grpc.BidiStreamingServer[voicev1.AudioUp, voicev1.AudioDown]) error {
	if _, err := stream.Recv(); err != nil {
		return err
	}
	close(s.received)
	return status.Error(codes.Unavailable, "p7 restarting")
}

// Pipeline: NodeVoiceService closes node stream when P-7 closes upstream
func TestNodeVoiceServiceClosesNodeStreamWhenP7ClosesUpstream(t *testing.T) {
	t.Parallel()
	key, err := nodes.ParseKey(alphaKey)
	if err != nil {
		t.Fatal(err)
	}
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Node("alpha"), key.Hash()); err != nil {
		t.Fatal(err)
	}

	voiceSrv := &closeAfterFirstVoiceServer{received: make(chan struct{})}
	p7 := grpc.NewServer()
	voicev1.RegisterVoiceServiceServer(p7, voiceSrv)
	p7Lis := bufconn.Listen(1 << 20)
	go func() {
		if err := p7.Serve(p7Lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(p7.Stop)

	p7Conn, err := grpc.NewClient("passthrough:///p7-close",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return p7Lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := p7Conn.Close(); err != nil {
			t.Error(err)
		}
	})

	l := New(store, slog.New(slog.DiscardHandler), WithVoiceClient(voicev1.NewVoiceServiceClient(p7Conn)))
	p1 := grpc.NewServer(grpc.StreamInterceptor(l.Authenticate))
	nodev1.RegisterNodeVoiceServiceServer(p1, l)
	p1Lis := bufconn.Listen(1 << 20)
	go func() {
		if err := p1.Serve(p1Lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(p1.Stop)

	p1Conn, err := grpc.NewClient("passthrough:///p1-close",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return p1Lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := p1Conn.Close(); err != nil {
			t.Error(err)
		}
	})

	ctx := metadata.AppendToOutgoingContext(t.Context(),
		tunnel.NameHeader, "alpha",
		tunnel.KeyHeader, tunnel.KeyScheme+alphaKey,
	)
	stream, err := nodev1.NewNodeVoiceServiceClient(p1Conn).Stream(ctx)
	if err != nil {
		t.Fatalf("Stream() error = %v", err)
	}
	if err := stream.Send(&voicev1.AudioUp{Node: "alpha", Epoch: 1, Seq: 0}); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	<-voiceSrv.received
	// Idle node does not send any more AudioUp frames; Recv must return promptly when P-7 closes.
	if _, err := stream.Recv(); err == nil {
		t.Fatal("Recv() returned nil error, want upstream close error")
	}
}
