package link

import (
	"context"
	"errors"
	"fmt"
	"io"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/nodes"
)

var _ nodes.FileTransfer = (*Link)(nil)

// Transfer streams a file chunk by chunk from src:srcPath to dst:dstPath over their reverse tunnels without buffering
// the file in memory, verifying end-to-end SHA-256 on the destination node.
func (l *Link) Transfer(ctx context.Context, src nodes.Name, srcPath string, dst nodes.Name, dstPath string, overwrite bool, requestID string) (nodes.TransferResult, error) {
	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	srcClient, err := l.client(streamCtx, src)
	if err != nil {
		return nodes.TransferResult{}, err
	}
	dstClient, err := l.client(streamCtx, dst)
	if err != nil {
		return nodes.TransferResult{}, err
	}
	readStream, err := srcClient.ReadFile(streamCtx, &nodev1.ReadFileRequest{
		RequestId: requestID,
		Path:      srcPath,
	})
	if err != nil {
		return nodes.TransferResult{}, fmt.Errorf("source node %s: %w", src, answered(ctx, err))
	}
	writeStream, err := dstClient.WriteFile(streamCtx)
	if err != nil {
		return nodes.TransferResult{}, fmt.Errorf("destination node %s: %w", dst, answered(ctx, err))
	}
	return relayChunks(ctx, src, dst, dstPath, overwrite, requestID, readStream, writeStream)
}

func relayChunks(
	ctx context.Context,
	src, dst nodes.Name,
	dstPath string,
	overwrite bool,
	requestID string,
	readStream interface {
		Recv() (*nodev1.FileChunk, error)
	},
	writeStream interface {
		Send(*nodev1.WriteFileRequest) error
		CloseAndRecv() (*nodev1.WriteFileResponse, error)
	},
) (nodes.TransferResult, error) {
	first := true
	for {
		chunk, err := readStream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nodes.TransferResult{}, fmt.Errorf("read from %s: %w", src, answered(ctx, err))
		}
		req := &nodev1.WriteFileRequest{
			Data:   chunk.GetData(),
			Sha256: chunk.GetSha256(),
			Eof:    chunk.GetEof(),
		}
		if first {
			req.RequestId, req.Path, req.Mode, req.Overwrite, first = requestID, dstPath, chunk.GetMode(), overwrite, false
		}
		if err := writeStream.Send(req); err != nil {
			return nodes.TransferResult{}, fmt.Errorf("write to %s: %w", dst, answered(ctx, err))
		}
		if chunk.GetEof() {
			break
		}
	}
	resp, err := writeStream.CloseAndRecv()
	if err != nil {
		return nodes.TransferResult{}, fmt.Errorf("commit on %s: %w", dst, answered(ctx, err))
	}
	return nodes.TransferResult{
		BytesWritten: resp.GetBytesWritten(),
		SHA256:       resp.GetSha256(),
	}, nil
}
