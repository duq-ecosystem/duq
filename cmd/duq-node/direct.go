package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/duq-ecosystem/duq/internal/node"
	"github.com/duq-ecosystem/duq/internal/node/host"
)

type hostDirectTransfer struct {
	transport host.DirectTransport
}

func (h hostDirectTransfer) OpenDirectRead(ctx context.Context, path string, offset int64, token string, ttlSeconds int32) (node.DirectSession, error) {
	sess, err := h.transport.OpenDirectRead(ctx, path, offset, token, ttlSeconds)
	if err != nil {
		return node.DirectSession{}, mapHostDirectErr(err)
	}
	return node.DirectSession{
		Addresses: sess.Addresses,
		TLSPin:    sess.TLSPin,
		TotalSize: sess.TotalSize,
		Mode:      sess.Mode,
	}, nil
}

func (h hostDirectTransfer) PullDirect(
	ctx context.Context,
	addresses []string,
	tlsPin, token, destPath string,
	mode uint32,
	overwrite bool,
	offset int64,
	dialTimeoutMs int32,
	onProgress func(node.DirectProgress) error,
) (node.DirectProgress, error) {
	var cb func(host.DirectProgress) error
	if onProgress != nil {
		cb = func(p host.DirectProgress) error {
			return onProgress(node.DirectProgress{
				BytesWritten: p.BytesWritten,
				TotalSize:    p.TotalSize,
				Done:         p.Done,
				SHA256:       p.SHA256,
			})
		}
	}
	final, err := h.transport.PullDirect(ctx, addresses, tlsPin, token, destPath, mode, overwrite, offset, dialTimeoutMs, cb)
	if err != nil {
		return node.DirectProgress{}, mapHostDirectErr(err)
	}
	return node.DirectProgress{
		BytesWritten: final.BytesWritten,
		TotalSize:    final.TotalSize,
		Done:         final.Done,
		SHA256:       final.SHA256,
	}, nil
}

func mapHostDirectErr(err error) error {
	switch {
	case errors.Is(err, host.ErrDirectUnavailable):
		return fmt.Errorf("%w: %w", node.ErrDirectUnavailable, err)
	case errors.Is(err, host.ErrDirectDigestMismatch):
		return fmt.Errorf("%w: %w", node.ErrDirectDigestMismatch, err)
	case errors.Is(err, host.ErrDirectOutOfRange):
		return fmt.Errorf("%w: %w", node.ErrDirectOutOfRange, err)
	default:
		return err
	}
}
