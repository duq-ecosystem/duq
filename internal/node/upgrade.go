package node

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/release"
	"github.com/duq-ecosystem/duq/internal/tunnel"
)

const maxNodeBinaryBytes = 128 << 20

var errUpgraded = errors.New("node upgraded")

// DownloadAndVerify downloads the latest duq-node binary over NodeUpdateService and verifies its SHA-256 digest
// and that the holder of releaseKey signed it for the version it comes with.
func DownloadAndVerify(ctx context.Context, conn grpc.ClientConnInterface, name nodes.Name, key nodes.Key, releaseKey ed25519.PublicKey) ([]byte, string, error) {
	return DownloadAndVerifyTarget(ctx, conn, name, key, releaseKey, "", "")
}

// DownloadAndVerifyTarget downloads the duq-node binary for (goos, goarch) over NodeUpdateService and verifies its
// SHA-256 digest and signature.
func DownloadAndVerifyTarget(ctx context.Context, conn grpc.ClientConnInterface, name nodes.Name, key nodes.Key, releaseKey ed25519.PublicKey, goos, goarch string) ([]byte, string, error) {
	authCtx := metadata.AppendToOutgoingContext(ctx, tunnel.NameHeader, name.String(), tunnel.KeyHeader, tunnel.KeyScheme+key.Text())
	stream, err := nodev1.NewNodeUpdateServiceClient(conn).DownloadBinary(authCtx, &nodev1.DownloadBinaryRequest{Os: goos, Arch: goarch})
	if err != nil {
		return nil, "", err
	}
	var buf bytes.Buffer
	var wantVer, wantHash string
	var signature []byte
	for {
		chunk, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, "", err
		}
		if wantVer == "" {
			wantVer = chunk.GetVersion()
		}
		if wantHash == "" {
			wantHash = chunk.GetSha256()
		}
		if signature == nil {
			signature = chunk.GetSignature()
		}
		if buf.Len()+len(chunk.GetData()) > maxNodeBinaryBytes {
			return nil, "", errors.New("node binary exceeds maximum size")
		}
		buf.Write(chunk.GetData())
	}
	data, version, err := verifyBinary(buf.Bytes(), wantVer, wantHash)
	if err != nil {
		return nil, "", err
	}
	if err := release.Verify(releaseKey, release.Node, version, data, signature); err != nil {
		return nil, "", err
	}
	return data, version, nil
}

func verifyBinary(data []byte, wantVer, wantHash string) ([]byte, string, error) {
	if len(data) == 0 || wantHash == "" {
		return nil, "", errors.New("incomplete node binary download")
	}
	sum := sha256.Sum256(data)
	gotHash := hex.EncodeToString(sum[:])
	if gotHash != wantHash {
		return nil, "", fmt.Errorf("node binary sha256 mismatch: got %s, want %s", gotHash, wantHash)
	}
	return data, wantVer, nil
}

// Upgrade downloads the latest binary over the core connection, replaces the executable, and triggers a clean exit once
// the RPC finishes so the service manager restarts on the new binary.
func (s *service) Upgrade(ctx context.Context, r *nodev1.UpgradeRequest) (*nodev1.UpgradeResponse, error) {
	s.node.Log.Info("upgrade request", "request_id", r.GetRequestId(), "target_version", r.GetTargetVersion())
	if s.node.ReplaceExecutable == nil || s.conn == nil {
		return nil, errors.New("node upgrade is not configured")
	}
	dlCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	data, ver, err := DownloadAndVerifyTarget(dlCtx, s.conn, s.node.Name, s.key, s.node.ReleaseKey, s.node.OS, s.node.Arch)
	if err != nil {
		s.node.Log.Error("upgrade download failed", "request_id", r.GetRequestId(), "error", err)
		return nil, err
	}
	if err := s.node.ReplaceExecutable(data); err != nil {
		s.node.Log.Error("upgrade replace failed", "request_id", r.GetRequestId(), "error", err)
		return nil, err
	}
	s.node.Log.Info("upgraded", "request_id", r.GetRequestId(), "version", ver)
	s.upgraded.Store(true)
	return &nodev1.UpgradeResponse{Version: ver}, nil
}
