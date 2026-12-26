package node_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/link"
	"github.com/duq-ecosystem/duq/internal/release"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
	"github.com/duq-ecosystem/duq/pkg/node"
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
	releaseKey, signer, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	// published says that the image of the core holds the signature.
	var published atomic.Bool
	l := link.New(store, slog.New(slog.DiscardHandler), link.WithNodeBinary(func() ([]byte, error) {
		return wantBin, nil
	}, func() ([]byte, error) {
		if !published.Load() {
			return nil, errors.New("no signature")
		}
		return ed25519.Sign(signer, release.Statement(release.Node, "rev-v2", wantBin)), nil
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
			Name:     node.FromNodesName(alpha),
			Revision: "rev-v1",
			Log:      slog.New(slog.DiscardHandler),
			TellReady: func(context.Context) error {
				once.Do(func() { close(ready) })
				return nil
			},
			ReleaseKey: releaseKey,
			ReplaceExecutable: func(data []byte) error {
				gotBin = bytes.Clone(data)
				return nil
			},
		}, node.FromNodesKey(key))
	}()
	<-ready

	if err := l.Upgrade(t.Context(), alpha, "req-0"); err == nil || gotBin != nil {
		t.Fatalf("l.Upgrade() from an image without a signature = %v, the node took %q; want an error and nothing", err, gotBin)
	}
	published.Store(true)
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
	// signature is sent as it is.
	signature []byte
}

func (m *mismatchUpdateServer) DownloadBinary(_ *nodev1.DownloadBinaryRequest, stream grpc.ServerStreamingServer[nodev1.BinaryChunk]) error {
	return stream.Send(&nodev1.BinaryChunk{Data: m.data, Sha256: m.hash, Signature: m.signature, Version: "v2"})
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
	releaseKey, signer, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := node.DownloadAndVerify(t.Context(), conn, node.FromNodesName(alpha), node.FromNodesKey(key), releaseKey); err == nil || !strings.Contains(err.Error(), "sha256 mismatch") {
		t.Fatalf("expected sha256 mismatch, got %v", err)
	}
	// Pipeline: A node refuses a program the project did not sign
	sum := sha256.Sum256(up.data)
	up.hash = hex.EncodeToString(sum[:])
	for name, signature := range map[string][]byte{
		"none":            nil,
		"another version": ed25519.Sign(signer, release.Statement(release.Node, "v1", up.data)),
	} {
		up.signature = signature
		if _, _, err := node.DownloadAndVerify(t.Context(), conn, node.FromNodesName(alpha), node.FromNodesKey(key), releaseKey); err == nil || !strings.Contains(err.Error(), "is not signed") {
			t.Fatalf("signature of %s: got %v, want a refusal", name, err)
		}
	}
	up.data = nil
	up.hash = ""
	if _, _, err := node.DownloadAndVerify(t.Context(), conn, node.FromNodesName(alpha), node.FromNodesKey(key), releaseKey); err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Fatalf("expected incomplete download error, got %v", err)
	}
}

// Pipeline: Core serves target node binary and signature for Windows and Linux
func TestPipelineCoreServesTargetNodeBinaryAndSignatureForWindowsAndLinux(t *testing.T) {
	t.Parallel()
	key, err := nodes.ParseKey(alphaKey)
	if err != nil {
		t.Fatal(err)
	}
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Node("alpha"), key.Hash()); err != nil {
		t.Fatal(err)
	}
	releaseKey, signer, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	winBin := []byte("MZ-windows-amd64")
	linuxBin := []byte("ELF-linux-amd64")
	l := link.New(store, slog.New(slog.DiscardHandler), link.WithNodeTargetBinary(func(goos, goarch string) ([]byte, []byte, error) {
		switch goos + "/" + goarch {
		case "windows/amd64":
			return winBin, ed25519.Sign(signer, release.Statement(release.Node, "rev-win", winBin)), nil
		case "/":
			return linuxBin, ed25519.Sign(signer, release.Statement(release.Node, "rev-win", linuxBin)), nil
		case "ioerr/amd64":
			return nil, nil, errors.New("disk io")
		default:
			return nil, nil, link.ErrTargetNotFound
		}
	}, "rev-win"))

	srv := grpc.NewServer(grpc.StreamInterceptor(l.Authenticate))
	desc, impl := l.Service()
	srv.RegisterService(desc, impl)
	nodev1.RegisterNodeUpdateServiceServer(srv, l)
	lis := bufconn.Listen(1 << 20)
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
	gotWin, ver, err := node.DownloadAndVerifyTarget(t.Context(), conn, node.FromNodesName(alpha), node.FromNodesKey(key), releaseKey, "windows", "amd64")
	if err != nil || !bytes.Equal(gotWin, winBin) || ver != "rev-win" {
		t.Fatalf("DownloadAndVerifyTarget(windows/amd64) = (%q, %q, %v)", gotWin, ver, err)
	}
	gotDef, _, err := node.DownloadAndVerify(t.Context(), conn, node.FromNodesName(alpha), node.FromNodesKey(key), releaseKey)
	if err != nil || !bytes.Equal(gotDef, linuxBin) {
		t.Fatalf("DownloadAndVerify(default) = (%q, %v)", gotDef, err)
	}
	if _, _, err := node.DownloadAndVerifyTarget(t.Context(), conn, node.FromNodesName(alpha), node.FromNodesKey(key), releaseKey, "plan9", "amd64"); status.Code(err) != codes.NotFound {
		t.Fatalf("DownloadAndVerifyTarget(plan9) code = %v, want NotFound (%v)", status.Code(err), err)
	}
	if _, _, err := node.DownloadAndVerifyTarget(t.Context(), conn, node.FromNodesName(alpha), node.FromNodesKey(key), releaseKey, "ioerr", "amd64"); status.Code(err) != codes.Internal {
		t.Fatalf("DownloadAndVerifyTarget(ioerr) code = %v, want Internal (%v)", status.Code(err), err)
	}
}

// Pipeline: Outdated node upgrades automatically on tunnel acceptance
func TestPipelineOutdatedNodeUpgradesAutomaticallyOnTunnelAcceptance(t *testing.T) {
	t.Parallel()
	key, err := nodes.ParseKey(alphaKey)
	if err != nil {
		t.Fatal(err)
	}
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Node("alpha"), key.Hash()); err != nil {
		t.Fatal(err)
	}
	winBin := []byte("MZ-windows-v2")
	releaseKey, signer, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	memStore := &memNodeStore{records: make(map[string]nodes.Record), upserted: make(chan struct{}, 4)}
	l := link.New(store, slog.New(slog.DiscardHandler),
		link.WithStore(memStore),
		link.WithNodeTargetBinary(func(goos, goarch string) ([]byte, []byte, error) {
			if goos != "windows" || goarch != "amd64" {
				return nil, nil, link.ErrTargetNotFound
			}
			return winBin, ed25519.Sign(signer, release.Statement(release.Node, "rev-v2", winBin)), nil
		}, "rev-v2"),
		link.WithAutoUpgrade(),
	)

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

	conn, err := grpc.NewClient("passthrough:///auto-upgrade-e2e",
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
	var gotBin []byte
	run1Err := make(chan error, 1)
	go func() {
		run1Err <- node.Run(t.Context(), conn, node.Node{
			Name:       node.FromNodesName(alpha),
			Revision:   "rev-v1",
			OS:         "windows",
			Arch:       "amd64",
			Log:        slog.New(slog.DiscardHandler),
			TellReady:  func(context.Context) error { return nil },
			ReleaseKey: releaseKey,
			ReplaceExecutable: func(data []byte) error {
				gotBin = bytes.Clone(data)
				return nil
			},
		}, node.FromNodesKey(key))
	}()
	if err := <-run1Err; err != nil {
		t.Fatalf("outdated node.Run exited with error = %v, want nil clean upgrade exit", err)
	}
	if !bytes.Equal(gotBin, winBin) {
		t.Fatalf("ReplaceExecutable got %q, want %q", gotBin, winBin)
	}

	readyV2 := make(chan struct{})
	var once sync.Once
	ctx2, cancel2 := context.WithCancel(t.Context())
	defer cancel2()
	run2Err := make(chan error, 1)
	go func() {
		run2Err <- node.Run(ctx2, conn, node.Node{
			Name:     node.FromNodesName(alpha),
			Revision: "rev-v2",
			OS:       "windows",
			Arch:     "amd64",
			Log:      slog.New(slog.DiscardHandler),
			TellReady: func(context.Context) error {
				once.Do(func() { close(readyV2) })
				return nil
			},
			ReleaseKey: releaseKey,
			ReplaceExecutable: func([]byte) error {
				return errors.New("unexpected upgrade when already on rev-v2")
			},
		}, node.FromNodesKey(key))
	}()
	<-readyV2
	<-memStore.upserted
	<-memStore.upserted
	ver, err := l.Version(t.Context(), alpha, "v2-check")
	if err != nil || ver != "rev-v2" {
		t.Fatalf("Version after auto-upgrade = (%q, %v), want rev-v2", ver, err)
	}
	rec, err := memStore.Get(t.Context(), alpha)
	if err != nil || rec.Version != "rev-v2" {
		t.Fatalf("stored node record = (%+v, %v), want Version=rev-v2", rec, err)
	}
	cancel2()
	if err := <-run2Err; err != nil {
		t.Fatalf("reconnected v2 node.Run = %v", err)
	}
}
