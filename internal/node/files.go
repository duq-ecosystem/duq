package node

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
)

// fileChunkSize is the streaming chunk size (256 KiB) used for ReadFile and WriteFile.
const fileChunkSize = 256 << 10

// AtomicWriter writes streamed file bytes to a temporary file and atomically commits or aborts on close.
type AtomicWriter interface {
	io.Writer
	Commit() error
	Abort() error
}

// FileStore provides streaming local file I/O for a node without exposing os to internal/node (A-3).
type FileStore interface {
	OpenRead(path string) (r io.ReadCloser, size int64, mode uint32, err error)
	OpenWrite(path string, mode uint32, overwrite bool) (AtomicWriter, error)
}

// ReadFile streams the file at req.Path in 256 KiB chunks with its size, mode, and final SHA-256 digest.
func (s *service) ReadFile(req *nodev1.ReadFileRequest, stream grpc.ServerStreamingServer[nodev1.FileChunk]) error {
	if s.node.Files == nil {
		return status.Error(codes.Unimplemented, "file transfer is not enabled on this node")
	}
	path := req.GetPath()
	if path == "" {
		return status.Error(codes.InvalidArgument, "path is required")
	}
	s.node.Log.Info("read file request", "request_id", req.GetRequestId(), "path", path)
	r, size, mode, err := s.node.Files.OpenRead(path)
	if err != nil {
		return status.Errorf(codes.FailedPrecondition, "open %q: %v", path, err)
	}
	defer func() {
		if cErr := r.Close(); cErr != nil {
			s.node.Log.Warn("close read file failed", "path", path, "error", cErr)
		}
	}()
	return streamFileChunks(stream, r, size, mode)
}

func streamFileChunks(stream grpc.ServerStreamingServer[nodev1.FileChunk], r io.Reader, size int64, mode uint32) error {
	buf := make([]byte, fileChunkSize)
	hasher := sha256.New()
	first := true
	for {
		n, readErr := r.Read(buf)
		if n > 0 {
			_, _ = hasher.Write(buf[:n]) //nolint:errcheck // sha256.Hash.Write never returns an error.
			chunk := &nodev1.FileChunk{Data: buf[:n]}
			if first {
				chunk.TotalSize, chunk.Mode, first = size, mode, false
			}
			if err := stream.Send(chunk); err != nil {
				return err
			}
		}
		if errors.Is(readErr, io.EOF) {
			final := &nodev1.FileChunk{Eof: true, Sha256: hex.EncodeToString(hasher.Sum(nil))}
			if first {
				final.TotalSize, final.Mode = size, mode
			}
			return stream.Send(final)
		}
		if readErr != nil {
			return status.Errorf(codes.Internal, "read file: %v", readErr)
		}
	}
}

// WriteFile receives a file streamed in chunks, writes it atomically, verifies SHA-256, and commits it.
func (s *service) WriteFile(stream grpc.ClientStreamingServer[nodev1.WriteFileRequest, nodev1.WriteFileResponse]) error {
	if s.node.Files == nil {
		return status.Error(codes.Unimplemented, "file transfer is not enabled on this node")
	}
	first, err := stream.Recv()
	if err != nil {
		return status.Errorf(codes.InvalidArgument, "receive initial chunk: %v", err)
	}
	path := first.GetPath()
	if path == "" {
		return status.Error(codes.InvalidArgument, "path is required")
	}
	s.node.Log.Info("write file request", "request_id", first.GetRequestId(), "path", path)
	w, err := s.node.Files.OpenWrite(path, first.GetMode(), first.GetOverwrite())
	if err != nil {
		return status.Errorf(codes.FailedPrecondition, "open %q for write: %v", path, err)
	}
	written, digest, err := s.receiveAndCommit(stream, first, w)
	if err != nil {
		if aErr := w.Abort(); aErr != nil {
			s.node.Log.Warn("abort write file failed", "path", path, "error", aErr)
		}
		return err
	}
	return stream.SendAndClose(&nodev1.WriteFileResponse{BytesWritten: written, Sha256: digest})
}

func (s *service) receiveAndCommit(
	stream grpc.ClientStreamingServer[nodev1.WriteFileRequest, nodev1.WriteFileResponse],
	msg *nodev1.WriteFileRequest,
	w AtomicWriter,
) (int64, string, error) {
	hasher := sha256.New()
	var written int64
	for {
		if data := msg.GetData(); len(data) > 0 {
			n, err := w.Write(data)
			if err != nil {
				return 0, "", status.Errorf(codes.Internal, "write chunk: %v", err)
			}
			_, _ = hasher.Write(data[:n]) //nolint:errcheck // sha256.Hash.Write never returns an error.
			written += int64(n)
		}
		if msg.GetEof() {
			return verifyAndCommit(w, written, hex.EncodeToString(hasher.Sum(nil)), msg.GetSha256())
		}
		var err error
		msg, err = stream.Recv()
		if errors.Is(err, io.EOF) {
			return 0, "", status.Error(codes.InvalidArgument, "stream ended before final eof chunk")
		}
		if err != nil {
			return 0, "", err
		}
	}
}

func verifyAndCommit(w AtomicWriter, written int64, actual, expected string) (int64, string, error) {
	if expected != "" && actual != expected {
		return 0, "", status.Error(codes.DataLoss, fmt.Sprintf("sha256 mismatch: got %s, want %s", actual, expected))
	}
	if err := w.Commit(); err != nil {
		return 0, "", status.Errorf(codes.Internal, "commit file: %v", err)
	}
	return written, actual, nil
}
