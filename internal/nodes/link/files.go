package link

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/nodes"
)

var _ nodes.FileTransfer = (*Link)(nil)

const (
	relayPipelineDepth   = 8
	maxZeroProgressRetry = 15
	initialRetryBackoff  = 500 * time.Millisecond
	maxRetryBackoff      = 5 * time.Second
)

// Transfer streams a file chunk by chunk from src:srcPath to dst:dstPath over their reverse tunnels using a bounded
// pipelined relay (constant RAM) and automatic resume from persisted partial bytes on transient disconnects.
func (l *Link) Transfer(ctx context.Context, src nodes.Name, srcPath string, dst nodes.Name, dstPath string, overwrite bool, requestID string) (nodes.TransferResult, error) {
	return l.transferWithBackoff(ctx, src, srcPath, dst, dstPath, overwrite, requestID, initialRetryBackoff, maxRetryBackoff)
}

func (l *Link) transferWithBackoff(
	ctx context.Context,
	src nodes.Name, srcPath string,
	dst nodes.Name, dstPath string,
	overwrite bool,
	requestID string,
	baseBackoff, capBackoff time.Duration,
) (nodes.TransferResult, error) {
	var (
		zeroProgress int
		digestRetry  int
		lastOffset   int64
	)
	for {
		if offErr := l.preflightTransfer(ctx, src, dst); offErr != nil {
			return nodes.TransferResult{}, offErr
		}
		res, offset, err := l.transferOnce(ctx, src, srcPath, dst, dstPath, overwrite, requestID)
		if err == nil {
			return res, nil
		}
		if ctx.Err() != nil {
			return nodes.TransferResult{}, ctx.Err()
		}
		if offset > lastOffset {
			lastOffset, zeroProgress = offset, 0
		}
		if isDigestMismatch(err) && digestRetry == 0 {
			digestRetry, lastOffset = 1, 0
			continue
		}
		zeroProgress++
		if !l.canRetryTransfer(src, dst, err, zeroProgress) { //nolint:contextcheck // inspects active reverse-tunnel headers, not the request context.
			return nodes.TransferResult{}, err
		}
		if waitErr := sleepBackoff(ctx, retryDelay(zeroProgress, baseBackoff, capBackoff)); waitErr != nil {
			return nodes.TransferResult{}, waitErr
		}
	}
}

func (l *Link) preflightTransfer(ctx context.Context, src, dst nodes.Name) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return l.checkTransferEndpoints(src, dst) //nolint:contextcheck // inspects active reverse-tunnel headers, not the request context.
}

func (l *Link) canRetryTransfer(src, dst nodes.Name, err error, zeroProgress int) bool {
	if zeroProgress > maxZeroProgressRetry || !isRetriableTransferErr(err) {
		return false
	}
	return l.checkTransferEndpoints(src, dst) == nil
}

func (l *Link) transferOnce(
	ctx context.Context,
	src nodes.Name, srcPath string,
	dst nodes.Name, dstPath string,
	overwrite bool,
	requestID string,
) (nodes.TransferResult, int64, error) {
	if isNestEndpoint(src) || isNestEndpoint(dst) {
		return l.transferOnceWithNest(ctx, src, srcPath, dst, dstPath, overwrite, requestID)
	}
	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	srcClient, err := l.client(streamCtx, src)
	if err != nil {
		return nodes.TransferResult{}, 0, err
	}
	dstClient, err := l.client(streamCtx, dst)
	if err != nil {
		return nodes.TransferResult{}, 0, err
	}
	offset, err := probePartialOffset(streamCtx, dstClient, dst, dstPath, requestID)
	if err != nil {
		return nodes.TransferResult{}, 0, err
	}
	if res, advanced, handled, err := l.tryDirectTransfer(streamCtx, srcClient, dstClient, src, srcPath, dst, dstPath, overwrite, offset, requestID); handled {
		return res, offset + advanced, err
	}
	if offset > 0 {
		nodes.ReportTransferProgress(streamCtx, nodes.TransferProgress{BytesTransferred: offset, Via: transferRouteRelay})
	}
	readStream, err := srcClient.ReadFile(streamCtx, &nodev1.ReadFileRequest{
		RequestId: requestID,
		Path:      srcPath,
		Offset:    offset,
	})
	if err != nil {
		return nodes.TransferResult{}, offset, fmt.Errorf("source node %s: %w", src, answered(ctx, err))
	}
	writeStream, err := dstClient.WriteFile(streamCtx)
	if err != nil {
		return nodes.TransferResult{}, offset, fmt.Errorf("destination node %s: %w", dst, answered(ctx, err))
	}
	res, relayed, err := relayChunksPipelined(streamCtx, src, dst, dstPath, overwrite, offset, requestID, readStream, writeStream)
	return res, offset + relayed, err
}

func probePartialOffset(ctx context.Context, dstClient nodev1.NodeServiceClient, dst nodes.Name, dstPath, requestID string) (int64, error) {
	resp, err := dstClient.StatPartial(ctx, &nodev1.StatPartialRequest{
		RequestId: requestID,
		Path:      dstPath,
	})
	if err != nil {
		if status.Code(err) == codes.Unimplemented {
			return 0, nil
		}
		return 0, fmt.Errorf("stat partial on %s: %w", dst, answered(ctx, err))
	}
	if !resp.GetExists() || resp.GetBytesWritten() <= 0 {
		return 0, nil
	}
	return resp.GetBytesWritten(), nil
}

type chunkMsg struct {
	chunk *nodev1.FileChunk
	err   error
}

type chunkReader interface {
	Recv() (*nodev1.FileChunk, error)
}

type chunkWriter interface {
	Send(*nodev1.WriteFileRequest) error
	CloseAndRecv() (*nodev1.WriteFileResponse, error)
}

func startChunkReader(ctx context.Context, readStream chunkReader) <-chan chunkMsg {
	ch := make(chan chunkMsg, relayPipelineDepth)
	go func() {
		defer close(ch)
		for {
			chunk, err := readStream.Recv()
			select {
			case ch <- chunkMsg{chunk: chunk, err: err}:
			case <-ctx.Done():
				return
			}
			if err != nil || chunk.GetEof() {
				return
			}
		}
	}()
	return ch
}

func relayChunksPipelined(
	ctx context.Context,
	src, dst nodes.Name,
	dstPath string,
	overwrite bool,
	offset int64,
	requestID string,
	readStream chunkReader,
	writeStream chunkWriter,
) (nodes.TransferResult, int64, error) {
	var (
		first   = true
		relayed int64
		total   int64
	)
	for msg := range startChunkReader(ctx, readStream) {
		if errors.Is(msg.err, io.EOF) {
			break
		}
		if msg.err != nil {
			// Half-close the write stream so the destination flushes and pauses already-sent chunks to .duqpart.
			_, _ = writeStream.CloseAndRecv() //nolint:errcheck // best-effort half-close before retrying from partial offset.
			return nodes.TransferResult{}, relayed, fmt.Errorf("read from %s: %w", src, answered(ctx, msg.err))
		}
		req := buildWriteReq(msg.chunk, first, requestID, dstPath, overwrite, offset)
		first = false
		if err := writeStream.Send(req); err != nil {
			return nodes.TransferResult{}, relayed, fmt.Errorf("write to %s: %w", dst, answered(ctx, err))
		}
		relayed += int64(len(msg.chunk.GetData()))
		if ts := msg.chunk.GetTotalSize(); ts > 0 {
			total = ts
		}
		nodes.ReportTransferProgress(ctx, nodes.TransferProgress{
			BytesTransferred: offset + relayed,
			TotalBytes:       total,
			Via:              "relay",
		})
		if msg.chunk.GetEof() {
			break
		}
	}
	return finishWriteStream(ctx, dst, relayed, writeStream)
}

func buildWriteReq(chunk *nodev1.FileChunk, first bool, requestID, dstPath string, overwrite bool, offset int64) *nodev1.WriteFileRequest {
	req := &nodev1.WriteFileRequest{
		Data:   chunk.GetData(),
		Sha256: chunk.GetSha256(),
		Eof:    chunk.GetEof(),
	}
	if first {
		req.RequestId, req.Path, req.Mode, req.Overwrite, req.Offset = requestID, dstPath, chunk.GetMode(), overwrite, offset
	}
	return req
}

func finishWriteStream(ctx context.Context, dst nodes.Name, relayed int64, writeStream chunkWriter) (nodes.TransferResult, int64, error) {
	resp, err := writeStream.CloseAndRecv()
	if err != nil {
		if status.Code(err) == codes.DataLoss {
			return nodes.TransferResult{}, relayed, fmt.Errorf("commit on %s: %w: %w", dst, errDigestMismatch, answered(ctx, err))
		}
		return nodes.TransferResult{}, relayed, fmt.Errorf("commit on %s: %w", dst, answered(ctx, err))
	}
	return nodes.TransferResult{
		BytesWritten: resp.GetBytesWritten(),
		SHA256:       resp.GetSha256(),
		Via:          transferRouteRelay,
	}, relayed, nil
}

var errDigestMismatch = errors.New("sha256 mismatch")

func isDigestMismatch(err error) bool {
	return errors.Is(err, errDigestMismatch)
}

func isRetriableTransferErr(err error) bool {
	return errors.Is(err, nodes.ErrNotConnected) ||
		errors.Is(err, nodes.ErrDisconnected) ||
		errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF)
}

func retryDelay(attempt int, base, capDelay time.Duration) time.Duration {
	d := base
	for i := 1; i < attempt && d < capDelay; i++ {
		d *= 2
		if d > capDelay {
			return capDelay
		}
	}
	return d
}

func sleepBackoff(ctx context.Context, d time.Duration) error {
	waitCtx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	<-waitCtx.Done()
	return ctx.Err()
}
