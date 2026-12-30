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
	"github.com/duq-ecosystem/duq/internal/nodes"
)

const nestEndpointName = "nest"

func isNestEndpoint(name nodes.Name) bool {
	return name.String() == nestEndpointName
}

func (l *Link) endpointConnected(name nodes.Name) bool {
	if !isNestEndpoint(name) {
		return l.Connected()[name.String()]
	}
	if l.nestFiles == nil {
		return false
	}
	if st, ok := l.nestFiles.(interface{ Status() (bool, string) }); ok {
		conn, _ := st.Status()
		return conn
	}
	if cn, ok := l.nestFiles.(interface{ Connected() bool }); ok {
		return cn.Connected()
	}
	return true
}

func (l *Link) checkTransferEndpoints(src, dst nodes.Name) error {
	if !l.endpointConnected(src) {
		return fmt.Errorf("source node %s: %w", src, nodes.ErrNotConnected)
	}
	if !l.endpointConnected(dst) {
		return fmt.Errorf("destination node %s: %w", dst, nodes.ErrNotConnected)
	}
	return nil
}

func (l *Link) listNestDir(ctx context.Context, path string, recursive bool, maxEntries int32, requestID string) (nodes.ListDirResult, error) {
	if err := ctx.Err(); err != nil {
		return nodes.ListDirResult{}, err
	}
	if l.nestFiles == nil {
		return nodes.ListDirResult{}, nodes.ErrNotConnected
	}
	res, err := l.nestFiles.ListDir(ctx, requestID, path, recursive, maxEntries)
	if err != nil {
		return nodes.ListDirResult{}, answered(ctx, nestStatusErr(err))
	}
	entries := make([]nodes.DirEntry, 0, len(res.Entries))
	for _, e := range res.Entries {
		entries = append(entries, nodes.DirEntry{
			Path:        e.Path,
			Name:        e.Name,
			IsDir:       e.IsDir,
			Size:        e.Size,
			ModTimeUnix: e.ModTimeUnix,
		})
	}
	return nodes.ListDirResult{
		RootPath:  res.RootPath,
		Entries:   entries,
		Truncated: res.Truncated,
	}, nil
}

func (l *Link) transferOnceWithNest(
	ctx context.Context,
	src nodes.Name, srcPath string,
	dst nodes.Name, dstPath string,
	overwrite bool,
	requestID string,
) (nodes.TransferResult, int64, error) {
	if l.nestFiles == nil {
		return nodes.TransferResult{}, 0, nodes.ErrNotConnected
	}
	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	offset, err := l.probeEndpointPartial(ctx, streamCtx, dst, dstPath, requestID)
	if err != nil {
		return nodes.TransferResult{}, 0, err
	}
	if offset > 0 {
		nodes.ReportTransferProgress(streamCtx, nodes.TransferProgress{BytesTransferred: offset, Via: transferRouteRelay})
	}
	readStream, closeRead, err := l.openEndpointReader(ctx, streamCtx, src, srcPath, offset, requestID)
	if err != nil {
		return nodes.TransferResult{}, offset, err
	}
	defer closeRead()

	writeStream, err := l.openEndpointWriter(ctx, streamCtx, dst)
	if err != nil {
		return nodes.TransferResult{}, offset, err
	}
	res, relayed, err := relayChunksPipelined(streamCtx, src, dst, dstPath, overwrite, offset, requestID, readStream, writeStream)
	return res, offset + relayed, err
}

func (l *Link) probeEndpointPartial(parentCtx, streamCtx context.Context, dst nodes.Name, dstPath, requestID string) (int64, error) {
	if isNestEndpoint(dst) {
		n, exists, err := l.nestFiles.StatPartial(streamCtx, requestID, dstPath)
		if err != nil {
			return 0, fmt.Errorf("stat partial on %s: %w", dst, answered(parentCtx, nestStatusErr(err)))
		}
		if !exists || n <= 0 {
			return 0, nil
		}
		return n, nil
	}
	dstClient, err := l.client(streamCtx, dst)
	if err != nil {
		return 0, err
	}
	return probePartialOffset(streamCtx, dstClient, dst, dstPath, requestID)
}

func (l *Link) openEndpointReader(parentCtx, streamCtx context.Context, src nodes.Name, srcPath string, offset int64, requestID string) (chunkReader, func(), error) {
	if isNestEndpoint(src) {
		r, err := l.nestFiles.ReadFile(streamCtx, requestID, srcPath, offset)
		if err != nil {
			return nil, nil, fmt.Errorf("source node %s: %w", src, answered(parentCtx, nestStatusErr(err)))
		}
		return &nestChunkReader{r: r}, func() {
			if cErr := r.Close(); cErr != nil && l.log != nil {
				l.log.Debug("close nest file reader", "error", cErr)
			}
		}, nil
	}
	srcClient, err := l.client(streamCtx, src)
	if err != nil {
		return nil, nil, err
	}
	rs, err := srcClient.ReadFile(streamCtx, &nodev1.ReadFileRequest{
		RequestId: requestID,
		Path:      srcPath,
		Offset:    offset,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("source node %s: %w", src, answered(parentCtx, err))
	}
	return rs, func() {}, nil
}

func (l *Link) openEndpointWriter(parentCtx, streamCtx context.Context, dst nodes.Name) (chunkWriter, error) {
	if isNestEndpoint(dst) {
		return &nestChunkWriter{ctx: streamCtx, files: l.nestFiles}, nil
	}
	dstClient, err := l.client(streamCtx, dst)
	if err != nil {
		return nil, err
	}
	ws, err := dstClient.WriteFile(streamCtx)
	if err != nil {
		return nil, fmt.Errorf("destination node %s: %w", dst, answered(parentCtx, err))
	}
	return ws, nil
}

type nestChunkReader struct {
	r nest.FileReader
}

func (n *nestChunkReader) Recv() (*nodev1.FileChunk, error) {
	ch, err := n.r.Recv()
	if errors.Is(err, io.EOF) {
		return nil, io.EOF
	}
	if err != nil {
		return nil, nestStatusErr(err)
	}
	return &nodev1.FileChunk{
		Data:      ch.Data,
		TotalSize: ch.TotalSize,
		Mode:      ch.Mode,
		Sha256:    ch.SHA256,
		Eof:       ch.EOF,
	}, nil
}

type nestChunkWriter struct {
	ctx   context.Context //nolint:containedctx // stream context scoped to transferOnceWithNest.
	files nest.Files
	w     nest.FileWriter
}

func (n *nestChunkWriter) Send(req *nodev1.WriteFileRequest) error {
	if n.w == nil {
		w, err := n.files.WriteFile(n.ctx, nest.WriteOpen{
			RequestID: req.GetRequestId(),
			Path:      req.GetPath(),
			Mode:      req.GetMode(),
			Overwrite: req.GetOverwrite(),
			Offset:    req.GetOffset(),
		})
		if err != nil {
			return nestStatusErr(err)
		}
		n.w = w
	}
	if err := n.w.Send(nest.WriteChunk{
		Data:   req.GetData(),
		SHA256: req.GetSha256(),
		EOF:    req.GetEof(),
	}); err != nil {
		return nestStatusErr(err)
	}
	return nil
}

func (n *nestChunkWriter) CloseAndRecv() (*nodev1.WriteFileResponse, error) {
	if n.w == nil {
		return nil, status.Error(codes.Unavailable, "write stream aborted before initial chunk")
	}
	res, err := n.w.CloseAndRecv()
	if err != nil {
		return nil, nestStatusErr(err)
	}
	return &nodev1.WriteFileResponse{
		BytesWritten: res.BytesWritten,
		Sha256:       res.SHA256,
	}, nil
}

func nestStatusErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	if errors.Is(err, nest.ErrDigestMismatch) {
		return status.Error(codes.DataLoss, err.Error())
	}
	if errors.Is(err, nest.ErrNotConnected) {
		return status.Error(codes.Unavailable, err.Error())
	}
	var re *nest.RemoteError
	if errors.As(err, &re) {
		return status.Error(codes.FailedPrecondition, re.Cause)
	}
	return status.Error(codes.Internal, err.Error())
}
