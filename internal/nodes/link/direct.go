package link

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/nodes"
)

const (
	directTokenBytes    = 32
	directDefaultTTLSec = 30
	directDefaultDialMs = 1500
	transferRouteLAN    = "lan"
	transferRouteRelay  = "relay"
)

func newDirectToken() (string, error) {
	var buf [directTokenBytes]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf[:]), nil
}

// tryDirectTransfer attempts a direct ephemeral TLS 1.3 LAN transfer before falling back to VPS relay.
// It returns handled=false when the caller should transparently continue with ReadFile/WriteFile relay.
func (l *Link) tryDirectTransfer(
	ctx context.Context,
	srcClient, dstClient nodev1.NodeServiceClient,
	src nodes.Name, srcPath string,
	dst nodes.Name, dstPath string,
	overwrite bool,
	offset int64,
	requestID string,
) (nodes.TransferResult, int64, bool, error) {
	token, err := newDirectToken()
	if err != nil {
		return nodes.TransferResult{}, 0, false, nil //nolint:nilerr // token RNG failure transparently falls back to relay.
	}
	openResp, err := srcClient.OpenDirectRead(ctx, &nodev1.OpenDirectReadRequest{
		RequestId:  requestID,
		Path:       srcPath,
		Offset:     offset,
		Token:      token,
		TtlSeconds: directDefaultTTLSec,
	})
	if err != nil {
		return handleOpenDirectErr(ctx, src, err)
	}
	if len(openResp.GetAddresses()) == 0 || openResp.GetTlsPin() == "" {
		return nodes.TransferResult{}, 0, false, nil
	}
	pullStream, err := dstClient.PullDirect(ctx, &nodev1.PullDirectRequest{
		RequestId:     requestID,
		Addresses:     openResp.GetAddresses(),
		TlsPin:        openResp.GetTlsPin(),
		Token:         token,
		DestPath:      dstPath,
		Mode:          openResp.GetMode(),
		Overwrite:     overwrite,
		Offset:        offset,
		DialTimeoutMs: directDefaultDialMs,
	})
	if err != nil {
		return handlePullDirectErr(ctx, dst, offset, offset, err)
	}
	return consumeDirectProgress(ctx, dst, offset, pullStream)
}

func handleOpenDirectErr(ctx context.Context, src nodes.Name, err error) (nodes.TransferResult, int64, bool, error) {
	if ctx.Err() != nil {
		return nodes.TransferResult{}, 0, true, ctx.Err()
	}
	code := status.Code(err)
	if code == codes.Unimplemented || code == codes.Unavailable || code == codes.DeadlineExceeded {
		return nodes.TransferResult{}, 0, false, nil
	}
	return nodes.TransferResult{}, 0, true, fmt.Errorf("source node %s: %w", src, answered(ctx, err))
}

func handlePullDirectErr(ctx context.Context, dst nodes.Name, offset, latestWritten int64, err error) (nodes.TransferResult, int64, bool, error) {
	advanced := max(latestWritten-offset, 0)
	if ctx.Err() != nil {
		return nodes.TransferResult{}, advanced, true, ctx.Err()
	}
	code := status.Code(err)
	if code == codes.Unimplemented {
		return nodes.TransferResult{}, 0, false, nil
	}
	if code == codes.Unavailable && advanced == 0 {
		return nodes.TransferResult{}, 0, false, nil
	}
	if code == codes.DataLoss {
		return nodes.TransferResult{}, advanced, true, fmt.Errorf("commit on %s: %w: %w", dst, errDigestMismatch, answered(ctx, err))
	}
	return nodes.TransferResult{}, advanced, true, fmt.Errorf("direct pull on %s: %w", dst, answered(ctx, err))
}

type directProgressReader interface {
	Recv() (*nodev1.PullDirectProgress, error)
}

func consumeDirectProgress(ctx context.Context, dst nodes.Name, offset int64, stream directProgressReader) (nodes.TransferResult, int64, bool, error) {
	latestWritten := offset
	for {
		msg, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			advanced := max(latestWritten-offset, 0)
			if advanced == 0 {
				return nodes.TransferResult{}, 0, false, nil
			}
			return nodes.TransferResult{}, advanced, true, fmt.Errorf("direct pull on %s: %w", dst, io.ErrUnexpectedEOF)
		}
		if err != nil {
			return handlePullDirectErr(ctx, dst, offset, latestWritten, err)
		}
		if msg.GetBytesWritten() > latestWritten {
			latestWritten = msg.GetBytesWritten()
		}
		nodes.ReportTransferProgress(ctx, nodes.TransferProgress{
			BytesTransferred: msg.GetBytesWritten(),
			TotalBytes:       msg.GetTotalSize(),
			Via:              transferRouteLAN,
		})
		if msg.GetDone() {
			advanced := max(msg.GetBytesWritten()-offset, 0)
			return nodes.TransferResult{
				BytesWritten: msg.GetBytesWritten(),
				SHA256:       msg.GetSha256(),
				Via:          transferRouteLAN,
			}, advanced, true, nil
		}
	}
}
