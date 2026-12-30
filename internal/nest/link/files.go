package link

import (
	"context"
	"errors"
	"fmt"
	"io"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/nest"
)

var _ nest.Files = (*Link)(nil)

// StatPartial returns the persisted partial transfer byte count for path on the server host.
func (l *Link) StatPartial(ctx context.Context, requestID, path string) (int64, bool, error) {
	client, err := l.client(ctx)
	if err != nil {
		return 0, false, err
	}
	resp, err := client.StatPartial(ctx, &nodev1.StatPartialRequest{
		RequestId: requestID,
		Path:      path,
	})
	if err != nil {
		if status.Code(err) == codes.Unimplemented {
			return 0, false, nil
		}
		return 0, false, answered(ctx, err)
	}
	if !resp.GetExists() || resp.GetBytesWritten() <= 0 {
		return 0, false, nil
	}
	return resp.GetBytesWritten(), true, nil
}

// ReadFile opens a streaming chunked reader from the server host starting at offset.
func (l *Link) ReadFile(ctx context.Context, requestID, path string, offset int64) (nest.FileReader, error) {
	client, err := l.client(ctx)
	if err != nil {
		return nil, err
	}
	streamCtx, cancel := context.WithCancel(ctx)
	stream, err := client.ReadFile(streamCtx, &nodev1.ReadFileRequest{
		RequestId: requestID,
		Path:      path,
		Offset:    offset,
	})
	if err != nil {
		cancel()
		return nil, answered(ctx, err)
	}
	return &linkFileReader{parentCtx: ctx, cancel: cancel, stream: stream}, nil
}

type linkFileReader struct {
	parentCtx context.Context //nolint:containedctx // preserves caller context for gRPC status mapping.
	cancel    context.CancelFunc
	stream    interface {
		Recv() (*nodev1.FileChunk, error)
	}
	closed bool
}

func (r *linkFileReader) Recv() (nest.FileChunk, error) {
	if r.closed {
		return nest.FileChunk{}, io.EOF
	}
	msg, err := r.stream.Recv()
	if errors.Is(err, io.EOF) {
		return nest.FileChunk{}, io.EOF
	}
	if err != nil {
		return nest.FileChunk{}, answered(r.parentCtx, err)
	}
	return nest.FileChunk{
		Data:      msg.GetData(),
		TotalSize: msg.GetTotalSize(),
		Mode:      msg.GetMode(),
		SHA256:    msg.GetSha256(),
		EOF:       msg.GetEof(),
	}, nil
}

func (r *linkFileReader) Close() error {
	r.closed = true
	r.cancel()
	return nil
}

// WriteFile opens a resumable atomic streaming writer on the server host starting at open.Offset.
func (l *Link) WriteFile(ctx context.Context, open nest.WriteOpen) (nest.FileWriter, error) {
	client, err := l.client(ctx)
	if err != nil {
		return nil, err
	}
	stream, err := client.WriteFile(ctx)
	if err != nil {
		return nil, answered(ctx, err)
	}
	return &linkFileWriter{
		ctx:    ctx,
		open:   open,
		stream: stream,
		first:  true,
	}, nil
}

type linkFileWriter struct {
	ctx    context.Context //nolint:containedctx // preserves caller context for gRPC status mapping.
	open   nest.WriteOpen
	stream interface {
		Send(*nodev1.WriteFileRequest) error
		CloseAndRecv() (*nodev1.WriteFileResponse, error)
	}
	first bool
}

func (w *linkFileWriter) Send(chunk nest.WriteChunk) error {
	req := &nodev1.WriteFileRequest{
		Data:   chunk.Data,
		Sha256: chunk.SHA256,
		Eof:    chunk.EOF,
	}
	if w.first {
		req.RequestId = w.open.RequestID
		req.Path = w.open.Path
		req.Mode = w.open.Mode
		req.Overwrite = w.open.Overwrite
		req.Offset = w.open.Offset
		w.first = false
	}
	if err := w.stream.Send(req); err != nil {
		return answered(w.ctx, err)
	}
	return nil
}

func (w *linkFileWriter) CloseAndRecv() (nest.WriteResult, error) {
	resp, err := w.stream.CloseAndRecv()
	if err != nil {
		if status.Code(err) == codes.DataLoss {
			return nest.WriteResult{}, fmt.Errorf("%w: %w", nest.ErrDigestMismatch, answered(w.ctx, err))
		}
		return nest.WriteResult{}, answered(w.ctx, err)
	}
	return nest.WriteResult{
		BytesWritten: resp.GetBytesWritten(),
		SHA256:       resp.GetSha256(),
	}, nil
}

// ListDir lists entries inside path (or the server user's home directory when empty) on the connected nest.
func (l *Link) ListDir(ctx context.Context, requestID, path string, recursive bool, maxEntries int32) (nest.ListDirResult, error) {
	client, err := l.client(ctx)
	if err != nil {
		return nest.ListDirResult{}, err
	}
	resp, err := client.ListDir(ctx, &nodev1.ListDirRequest{
		RequestId:  requestID,
		Path:       path,
		Recursive:  recursive,
		MaxEntries: maxEntries,
	})
	if err != nil {
		return nest.ListDirResult{}, answered(ctx, err)
	}
	entries := make([]nest.DirEntry, 0, len(resp.GetEntries()))
	for _, e := range resp.GetEntries() {
		entries = append(entries, nest.DirEntry{
			Path:        e.GetPath(),
			Name:        e.GetName(),
			IsDir:       e.GetIsDir(),
			Size:        e.GetSize(),
			ModTimeUnix: e.GetModTimeUnix(),
		})
	}
	return nest.ListDirResult{
		RootPath:  resp.GetRootPath(),
		Entries:   entries,
		Truncated: resp.GetTruncated(),
	}, nil
}
