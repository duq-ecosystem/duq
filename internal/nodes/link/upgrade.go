package link

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"slices"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/tunnel"
)

// WithNodeBinary configures the readers of the duq-node binary and of its signature, and the core revision, served over
// NodeUpdateService.
func WithNodeBinary(read, signature func() ([]byte, error), revision string) Option {
	return func(l *Link) {
		l.readBinary = read
		l.readSignature = signature
		l.revision = revision
	}
}

// ErrTargetNotFound reports that no node binary exists for the requested platform.
var ErrTargetNotFound = os.ErrNotExist

// WithNodeTargetBinary configures a multi-target reader of the duq-node binary and its signature for NodeUpdateService.
func WithNodeTargetBinary(read func(goos, goarch string) (binary, signature []byte, err error), revision string) Option {
	return func(l *Link) {
		l.readTargetBinary = read
		l.revision = revision
	}
}

func (l *Link) trackStream(nodeName string, cancel context.CancelFunc) func() {
	l.streamsMu.Lock()
	if l.streams == nil {
		l.streams = make(map[string][]context.CancelFunc)
	}
	l.streams[nodeName] = append(l.streams[nodeName], cancel)
	idx := len(l.streams[nodeName]) - 1
	l.streamsMu.Unlock()
	return func() {
		l.streamsMu.Lock()
		defer l.streamsMu.Unlock()
		list := l.streams[nodeName]
		if idx < len(list) {
			list[idx] = nil
		}
		if !slices.ContainsFunc(list, func(fn context.CancelFunc) bool { return fn != nil }) {
			delete(l.streams, nodeName)
		}
	}
}

// Disconnect closes all open reverse tunnels and audio streams for name immediately.
func (l *Link) Disconnect(name nodes.Name) {
	target := name.String()
	for _, ch := range l.tunnels.AllReverseTunnels() {
		if value(ch.Context(), tunnel.NameHeader) == target {
			ch.Close()
		}
	}
	l.streamsMu.Lock()
	cancels := slices.Clone(l.streams[target])
	delete(l.streams, target)
	l.streamsMu.Unlock()
	for _, cancel := range cancels {
		if cancel != nil {
			cancel()
		}
	}
}

// Upgrade asks the connected node name to download the core's latest binary and restart.
func (l *Link) Upgrade(ctx context.Context, name nodes.Name, requestID string) error {
	client, err := l.client(ctx, name)
	if err != nil {
		return err
	}
	if _, err := client.Upgrade(ctx, &nodev1.UpgradeRequest{RequestId: requestID, TargetVersion: l.revision}); err != nil {
		return answered(ctx, err)
	}
	l.Disconnect(name) //nolint:contextcheck // Disconnect inspects stored tunnel contexts, not caller ctx.
	return nil
}

// DownloadBinary authenticates the requesting node and streams the duq-node binary in 64 KB chunks with SHA-256 and its
// signature.
func (l *Link) DownloadBinary(req *nodev1.DownloadBinaryRequest, stream grpc.ServerStreamingServer[nodev1.BinaryChunk]) error {
	if _, err := l.authenticate(stream.Context()); err != nil {
		return err
	}
	data, signature, err := l.readBinaryForRequest(req)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])

	const chunkSize = 64 * 1024
	for offset := 0; offset < len(data); offset += chunkSize {
		end := min(offset+chunkSize, len(data))
		msg := &nodev1.BinaryChunk{Data: data[offset:end]}
		if offset == 0 {
			msg.Version = l.revision
			msg.Sha256 = digest
			msg.Signature = signature
		}
		if err := stream.Send(msg); err != nil {
			return err
		}
	}
	return nil
}

func (l *Link) readBinaryForRequest(req *nodev1.DownloadBinaryRequest) ([]byte, []byte, error) {
	if l.readTargetBinary != nil {
		data, sig, err := l.readTargetBinary(req.GetOs(), req.GetArch())
		if errors.Is(err, ErrTargetNotFound) {
			return nil, nil, status.Error(codes.NotFound, "node binary for target platform is not available")
		}
		if err != nil {
			return nil, nil, status.Errorf(codes.Internal, "read node binary: %v", err)
		}
		return data, sig, nil
	}
	if l.readBinary == nil {
		return nil, nil, status.Error(codes.Unavailable, "node binary is not available")
	}
	data, err := l.readBinary()
	if err != nil {
		return nil, nil, status.Errorf(codes.Internal, "read node binary: %v", err)
	}
	signature, err := l.readSignature()
	if err != nil {
		return nil, nil, status.Errorf(codes.Internal, "read node signature: %v", err)
	}
	return data, signature, nil
}
