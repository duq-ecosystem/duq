package link

import (
	"context"
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/ui"
)

func uiAnswered(ctx context.Context, capability string, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	s := status.Convert(err)
	if s.Code() == codes.Canceled {
		return nodes.ErrDisconnected
	}
	if s.Code() == codes.Unavailable {
		return nodes.ErrNotConnected
	}
	if s.Code() == codes.FailedPrecondition {
		return fmt.Errorf("%w: %w", ui.ErrUnavailable, &nodes.RemoteError{Cause: s.Message()})
	}
	if s.Code() == codes.Unimplemented {
		return fmt.Errorf("%w: %w", ui.ErrUnavailable, &nodes.RemoteError{
			Cause: fmt.Sprintf("%s capability is not supported by this node (upgrade duq-node): %s", capability, s.Message()),
		})
	}
	return &nodes.RemoteError{Cause: s.Message()}
}
