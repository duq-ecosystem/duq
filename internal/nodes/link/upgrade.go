package link

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/jhump/grpctunnel"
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

const maxAutoUpgradeAttempts = 2

// WithAutoUpgrade enables event-driven automatic upgrades on tunnel acceptance when a connected node reports a
// version different from the core's revision.
func WithAutoUpgrade() Option {
	return func(l *Link) {
		l.autoUpgrade = true
	}
}

func (l *Link) hasBinarySource() bool {
	return l.readTargetBinary != nil || l.readBinary != nil
}

// Disconnect closes all open reverse tunnels and audio streams for name immediately.
func (l *Link) Disconnect(name nodes.Name) {
	target := name.String()
	for _, ch := range l.tunnels.AllReverseTunnels() {
		if value(ch.Context(), tunnel.NameHeader) == target {
			ch.Close()
		}
	}
	l.cancelStreams(target)
}

func (l *Link) cancelStreams(target string) {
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
	l.resetAutoUpgrade(name.String())
	return nil
}

func (l *Link) resetAutoUpgrade(target string) {
	l.upgradeMu.Lock()
	delete(l.autoAttempts, target)
	l.upgradeMu.Unlock()
}

func (l *Link) claimAutoUpgrade(target string) bool {
	l.upgradeMu.Lock()
	defer l.upgradeMu.Unlock()
	if l.upgradeInFlight[target] || l.autoAttempts[target] >= maxAutoUpgradeAttempts {
		return false
	}
	l.upgradeInFlight[target] = true
	return true
}

func (l *Link) finishAutoUpgrade(target string, err error) {
	l.upgradeMu.Lock()
	defer l.upgradeMu.Unlock()
	delete(l.upgradeInFlight, target)
	if err == nil || status.Code(err) == codes.Canceled {
		return
	}
	if isPermanentUpgradeError(err) {
		l.autoAttempts[target] = maxAutoUpgradeAttempts
		return
	}
	l.autoAttempts[target]++
}

func isPermanentUpgradeError(err error) bool {
	s := status.Convert(err)
	if s.Code() == codes.NotFound || s.Code() == codes.Unimplemented {
		return true
	}
	msg := s.Message()
	return strings.Contains(msg, "not available") ||
		strings.Contains(msg, "is not signed") ||
		strings.Contains(msg, "not configured")
}

func (l *Link) maybeAutoUpgrade(ch grpctunnel.TunnelChannel, name nodes.Name, nodeVersion string) {
	if !l.autoUpgrade || !l.hasBinarySource() || l.revision == "" || nodeVersion == "" || strings.HasPrefix(nodeVersion, nodes.AndroidRevisionPrefix) {
		return
	}
	target := name.String()
	if nodeVersion == l.revision {
		l.resetAutoUpgrade(target)
		return
	}
	if !l.claimAutoUpgrade(target) {
		return
	}
	go l.runAutoUpgrade(ch, target, nodeVersion)
}

func (l *Link) runAutoUpgrade(ch grpctunnel.TunnelChannel, target, fromVersion string) {
	ctx, cancel := context.WithTimeout(ch.Context(), 2*time.Minute)
	defer cancel()
	resp, err := nodev1.NewNodeServiceClient(ch).Upgrade(ctx, &nodev1.UpgradeRequest{
		RequestId:     "auto-" + l.revision,
		TargetVersion: l.revision,
	})
	l.finishAutoUpgrade(target, err)
	if err != nil {
		l.log.Warn("node auto-upgrade failed", "node", target, "from_version", fromVersion, "target_version", l.revision, "error", err)
		return
	}
	l.log.Info("node auto-upgraded", "node", target, "from_version", fromVersion, "version", resp.GetVersion())
	ch.Close()
	l.cancelStreams(target)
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
