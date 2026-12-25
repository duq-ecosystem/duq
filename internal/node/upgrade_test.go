package node_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net"
	"strings"
	"sync"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/node"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/link"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

// Pipeline: Remote node upgrades binary over tunnel with SHA-256 verification
func TestPipelineRemoteNodeUpgradesBinaryOverTunnelWithSHA256Verification(t *testing.T) {
	t.Parallel()
	key, err := nodes.ParseKey(alphaKey)
	if err != nil {
		t.Fatal(err)
	}
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Node("alpha"), key.Hash()); err != nil {
		t.Fatal(err)
	}
	wantBin := []byte("ELF-duq-node-v2-payload")
	l := link.New(store, slog.New(slog.DiscardHandler), link.WithNodeBinary(func() ([]byte, error) {
		return wantBin, nil
	}, "rev-v2"))

	srv := grpc.NewServer(grpc.StreamInterceptor(l.Authenticate))
	desc, impl := l.Service()
	srv.RegisterService(desc, impl)
	nodev1.RegisterNodeUpdateServiceServer(srv, l)
	lis := bufconn.Listen(1 << 20)
	go func() {
		if err := srv.Serve(lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///upgrade-check",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	})

	alpha, err := nodes.ParseName("alpha")
	if err != nil {
		t.Fatal(err)
	}
	ready := make(chan struct{})
	runDone := make(chan error, 1)
	var once sync.Once
	var gotBin []byte
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() {
		runDone <- node.Run(ctx, conn, node.Node{
			Name:         alpha,
			Revision:     "rev-v1",
			Log:          slog.New(slog.DiscardHandler),
			SwitchEngine: func(context.Context, string) error { return nil },
			TellReady: func(context.Context) error {
				once.Do(func() { close(ready) })
				return nil
			},
			ReplaceExecutable: func(data []byte) error {
				gotBin = bytes.Clone(data)
				return nil
			},
		}, key)
	}()
	<-ready

	if err := l.Upgrade(t.Context(), alpha, "req-1"); err != nil {
		t.Fatalf("l.Upgrade() error = %v", err)
	}
	if !bytes.Equal(gotBin, wantBin) {
		t.Fatalf("ReplaceExecutable got %q, want %q", gotBin, wantBin)
	}
	if err := <-runDone; err != nil {
		t.Fatalf("node.Run exited with error after upgrade: %v", err)
	}
}

type mismatchUpdateServer struct {
	nodev1.UnimplementedNodeUpdateServiceServer
	data []byte
	hash string
}

func (m *mismatchUpdateServer) DownloadBinary(_ *nodev1.DownloadBinaryRequest, stream grpc.ServerStreamingServer[nodev1.BinaryChunk]) error {
	return stream.Send(&nodev1.BinaryChunk{Data: m.data, Sha256: m.hash, Version: "v2"})
}

func TestDownloadAndVerifyErrors(t *testing.T) {
	t.Parallel()
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	up := &mismatchUpdateServer{data: []byte("abc"), hash: "0000"}
	nodev1.RegisterNodeUpdateServiceServer(srv, up)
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

	alpha, err := nodes.ParseName("alpha")
	if err != nil {
		t.Fatal(err)
	}
	key, err := nodes.ParseKey(strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := node.DownloadAndVerify(t.Context(), conn, alpha, key); err == nil || !strings.Contains(err.Error(), "sha256 mismatch") {
		t.Fatalf("expected sha256 mismatch, got %v", err)
	}
	up.data = nil
	up.hash = ""
	if _, _, err := node.DownloadAndVerify(t.Context(), conn, alpha, key); err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Fatalf("expected incomplete download error, got %v", err)
	}
}
