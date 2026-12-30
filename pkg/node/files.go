package node

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
)

// fileChunkSize is the streaming chunk size (1 MiB) used for high-throughput ReadFile and WriteFile.
const fileChunkSize = 1 << 20

// AtomicWriter writes streamed file bytes to a resumable partial file and commits, pauses, or aborts it.
type AtomicWriter interface {
	io.Writer
	HashPrefix(dst io.Writer) (int64, error)
	Commit() error
	Pause() error
	Abort() error
}

// FileStore provides streaming local file I/O for a node without exposing os to internal/node (A-3).
type FileStore interface {
	OpenRead(path string) (r io.ReadCloser, size int64, mode uint32, err error)
	StatPartial(path string) (bytesWritten int64, exists bool, err error)
	OpenWrite(path string, mode uint32, overwrite bool, offset int64) (AtomicWriter, error)
}

// StatPartial reports the persisted partial transfer byte count for req.Path so interrupted transfers can resume.
func (s *service) StatPartial(_ context.Context, req *nodev1.StatPartialRequest) (*nodev1.StatPartialResponse, error) {
	return ServeStatPartial(s.node.Files, req)
}

// ServeStatPartial serves StatPartial against files for NodeService and NestService without duplicating logic.
func ServeStatPartial(files FileStore, req *nodev1.StatPartialRequest) (*nodev1.StatPartialResponse, error) {
	if files == nil {
		return nil, status.Error(codes.Unimplemented, "file transfer is not enabled on this node")
	}
	path := req.GetPath()
	if path == "" {
		return nil, status.Error(codes.InvalidArgument, "path is required")
	}
	n, exists, err := files.StatPartial(path)
	if err != nil {
		return nil, status.Errorf(codes.FailedPrecondition, "stat partial %q: %v", path, err)
	}
	return &nodev1.StatPartialResponse{BytesWritten: n, Exists: exists}, nil
}

// ReadFile streams the file at req.Path from req.Offset in 1 MiB chunks with its size, mode, and full-file SHA-256.
func (s *service) ReadFile(req *nodev1.ReadFileRequest, stream grpc.ServerStreamingServer[nodev1.FileChunk]) error {
	return ServeReadFile(s.node.Log, s.node.Files, req, stream)
}

func loggerOrDiscard(log *slog.Logger) *slog.Logger {
	if log != nil {
		return log
	}
	return slog.New(slog.DiscardHandler)
}

// ServeReadFile serves chunked ReadFile streaming against files for NodeService and NestService.
func ServeReadFile(log *slog.Logger, files FileStore, req *nodev1.ReadFileRequest, stream grpc.ServerStreamingServer[nodev1.FileChunk]) error {
	if files == nil {
		return status.Error(codes.Unimplemented, "file transfer is not enabled on this node")
	}
	path := req.GetPath()
	if path == "" {
		return status.Error(codes.InvalidArgument, "path is required")
	}
	offset := req.GetOffset()
	if offset < 0 {
		return status.Error(codes.InvalidArgument, "offset must be non-negative")
	}
	logger := loggerOrDiscard(log)
	logger.Info("read file request", "request_id", req.GetRequestId(), "path", path, "offset", offset)
	r, size, mode, err := files.OpenRead(path)
	if err != nil {
		return status.Errorf(codes.FailedPrecondition, "open %q: %v", path, err)
	}
	defer func() {
		if cErr := r.Close(); cErr != nil {
			logger.Warn("close read file failed", "path", path, "error", cErr)
		}
	}()
	if offset > size {
		return status.Errorf(codes.OutOfRange, "offset %d exceeds file size %d", offset, size)
	}
	return streamFileChunks(stream, r, size, mode, offset)
}

func streamFileChunks(stream grpc.ServerStreamingServer[nodev1.FileChunk], r io.Reader, size int64, mode uint32, offset int64) error {
	hasher := sha256.New()
	if offset > 0 {
		if _, err := io.CopyN(hasher, r, offset); err != nil {
			return status.Errorf(codes.Internal, "hash prefix up to %d: %v", offset, err)
		}
	}
	buf := make([]byte, fileChunkSize)
	first := true
	for {
		n, readErr := r.Read(buf)
		if n > 0 {
			_, _ = hasher.Write(buf[:n])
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

// WriteFile receives a file streamed in chunks from offset, verifies full-file SHA-256, and commits it atomically.
// On transient stream errors, the partial file is synced and preserved so a subsequent call can resume.
func (s *service) WriteFile(stream grpc.ClientStreamingServer[nodev1.WriteFileRequest, nodev1.WriteFileResponse]) error {
	return ServeWriteFile(s.node.Log, s.node.Files, stream)
}

// ServeWriteFile serves resumable atomic WriteFile streaming against files for NodeService and NestService.
func ServeWriteFile(log *slog.Logger, files FileStore, stream grpc.ClientStreamingServer[nodev1.WriteFileRequest, nodev1.WriteFileResponse]) error {
	if files == nil {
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
	offset := first.GetOffset()
	if offset < 0 {
		return status.Error(codes.InvalidArgument, "offset must be non-negative")
	}
	logger := loggerOrDiscard(log)
	logger.Info("write file request", "request_id", first.GetRequestId(), "path", path, "offset", offset)
	w, err := files.OpenWrite(path, first.GetMode(), first.GetOverwrite(), offset)
	if err != nil {
		return status.Errorf(codes.FailedPrecondition, "open %q for write: %v", path, err)
	}
	written, digest, err := receiveAndCommit(stream, first, w, offset)
	if err != nil {
		cleanupWrite(logger, path, w, err)
		return err
	}
	return stream.SendAndClose(&nodev1.WriteFileResponse{BytesWritten: written, Sha256: digest})
}

func cleanupWrite(log *slog.Logger, path string, w AtomicWriter, err error) {
	if status.Code(err) == codes.DataLoss {
		if aErr := w.Abort(); aErr != nil {
			log.Warn("abort write file failed", "path", path, "error", aErr)
		}
		return
	}
	if pErr := w.Pause(); pErr != nil {
		log.Warn("pause write file failed", "path", path, "error", pErr)
	}
}

func receiveAndCommit(
	stream grpc.ClientStreamingServer[nodev1.WriteFileRequest, nodev1.WriteFileResponse],
	msg *nodev1.WriteFileRequest,
	w AtomicWriter,
	offset int64,
) (int64, string, error) {
	hasher := sha256.New()
	var written int64
	if offset > 0 {
		n, err := w.HashPrefix(hasher)
		if err != nil {
			return 0, "", status.Errorf(codes.Internal, "hash existing prefix: %v", err)
		}
		written = n
	}
	for {
		if data := msg.GetData(); len(data) > 0 {
			n, err := w.Write(data)
			if err != nil {
				return 0, "", status.Errorf(codes.Internal, "write chunk: %v", err)
			}
			_, _ = hasher.Write(data[:n])
			written += int64(n)
		}
		if msg.GetEof() {
			return verifyAndCommit(w, written, hex.EncodeToString(hasher.Sum(nil)), msg.GetSha256())
		}
		var err error
		msg, err = stream.Recv()
		if errors.Is(err, io.EOF) {
			return 0, "", status.Error(codes.Unavailable, "stream ended before final eof chunk")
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
