package node

import (
	"context"
	"errors"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
)

// ErrDirectUnavailable indicates a direct LAN transfer could not connect or authenticate before any data moved.
var ErrDirectUnavailable = errors.New("direct LAN transfer unavailable")

// ErrDirectDigestMismatch indicates the received file digest did not match the sender trailer.
var ErrDirectDigestMismatch = errors.New("direct LAN sha256 mismatch")

// ErrDirectOutOfRange indicates the requested read offset exceeds the source file size.
var ErrDirectOutOfRange = errors.New("direct LAN offset exceeds file size")

// DirectSession describes an open one-shot TLS 1.3 LAN listener on a source node.
type DirectSession struct {
	Addresses []string
	TLSPin    string
	TotalSize int64
	Mode      uint32
}

// DirectProgress reports incremental or completed bytes written during a direct LAN transfer.
type DirectProgress struct {
	BytesWritten int64
	TotalSize    int64
	Done         bool
	SHA256       string
}

// DirectTransfer provides ephemeral TLS 1.3 LAN file transfers without exposing net or os to internal/node (A-3).
type DirectTransfer interface {
	OpenDirectRead(ctx context.Context, path string, offset int64, token string, ttlSeconds int32) (DirectSession, error)
	PullDirect(ctx context.Context, addresses []string, tlsPin, token, destPath string, mode uint32, overwrite bool, offset int64, dialTimeoutMs int32, onProgress func(DirectProgress) error) (DirectProgress, error)
}

// OpenDirectRead exposes req.Path from req.Offset over a one-shot ephemeral TLS 1.3 LAN listener.
func (s *service) OpenDirectRead(ctx context.Context, req *nodev1.OpenDirectReadRequest) (*nodev1.OpenDirectReadResponse, error) {
	if s.node.Direct == nil {
		return nil, status.Error(codes.Unimplemented, "direct LAN transfer is not enabled on this node")
	}
	if req.GetPath() == "" || req.GetToken() == "" || req.GetOffset() < 0 {
		return nil, status.Error(codes.InvalidArgument, "path, token, and non-negative offset are required")
	}
	s.node.Log.Info("open direct read request", "request_id", req.GetRequestId(), "path", req.GetPath(), "offset", req.GetOffset())
	sess, err := s.node.Direct.OpenDirectRead(ctx, req.GetPath(), req.GetOffset(), req.GetToken(), req.GetTtlSeconds())
	if err != nil {
		return nil, mapDirectReadErr(req.GetPath(), err)
	}
	return &nodev1.OpenDirectReadResponse{
		Addresses: sess.Addresses,
		TlsPin:    sess.TLSPin,
		TotalSize: sess.TotalSize,
		Mode:      sess.Mode,
	}, nil
}

// PullDirect connects to a peer node's ephemeral TLS 1.3 LAN listener and streams progress back to the core.
func (s *service) PullDirect(req *nodev1.PullDirectRequest, stream grpc.ServerStreamingServer[nodev1.PullDirectProgress]) error {
	if s.node.Direct == nil {
		return status.Error(codes.Unimplemented, "direct LAN transfer is not enabled on this node")
	}
	if len(req.GetAddresses()) == 0 || req.GetTlsPin() == "" || req.GetToken() == "" || req.GetDestPath() == "" || req.GetOffset() < 0 {
		return status.Error(codes.InvalidArgument, "addresses, tls_pin, token, dest_path, and non-negative offset are required")
	}
	s.node.Log.Info("pull direct request", "request_id", req.GetRequestId(), "dest_path", req.GetDestPath(), "offset", req.GetOffset())
	final, err := s.node.Direct.PullDirect(
		stream.Context(),
		req.GetAddresses(),
		req.GetTlsPin(),
		req.GetToken(),
		req.GetDestPath(),
		req.GetMode(),
		req.GetOverwrite(),
		req.GetOffset(),
		req.GetDialTimeoutMs(),
		func(p DirectProgress) error {
			return stream.Send(&nodev1.PullDirectProgress{
				BytesWritten: p.BytesWritten,
				TotalSize:    p.TotalSize,
				Done:         p.Done,
				Sha256:       p.SHA256,
			})
		},
	)
	if err != nil {
		return mapDirectPullErr(req.GetDestPath(), err)
	}
	return stream.Send(&nodev1.PullDirectProgress{
		BytesWritten: final.BytesWritten,
		TotalSize:    final.TotalSize,
		Done:         true,
		Sha256:       final.SHA256,
	})
}

func mapDirectReadErr(path string, err error) error {
	if errors.Is(err, ErrDirectOutOfRange) {
		return status.Errorf(codes.OutOfRange, "open direct read %q: %v", path, err)
	}
	if errors.Is(err, ErrDirectUnavailable) {
		return status.Errorf(codes.Unavailable, "open direct read %q: %v", path, err)
	}
	return status.Errorf(codes.FailedPrecondition, "open direct read %q: %v", path, err)
}

func mapDirectPullErr(path string, err error) error {
	if errors.Is(err, ErrDirectDigestMismatch) {
		return status.Errorf(codes.DataLoss, "pull direct %q: %v", path, err)
	}
	if errors.Is(err, ErrDirectUnavailable) {
		return status.Errorf(codes.Unavailable, "pull direct %q: %v", path, err)
	}
	return status.Errorf(codes.FailedPrecondition, "pull direct %q: %v", path, err)
}
