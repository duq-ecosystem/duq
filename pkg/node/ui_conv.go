package node

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	uiv1 "github.com/duq-ecosystem/duq/internal/gen/duq/ui/v1"
	"github.com/duq-ecosystem/duq/internal/ui"
	"github.com/duq-ecosystem/duq/internal/ui/wire"
)

func mapUIRunnerError(action string, err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return status.Errorf(codes.DeadlineExceeded, "%s: %v", action, err)
	}
	if errors.Is(err, context.Canceled) {
		return status.Errorf(codes.Canceled, "%s: %v", action, err)
	}
	if errors.Is(err, ui.ErrUnavailable) {
		return status.Errorf(codes.FailedPrecondition, "%s: %v", action, err)
	}
	if st, ok := status.FromError(err); ok && st.Code() != codes.Unknown {
		return status.Errorf(st.Code(), "%s: %s", action, st.Message())
	}
	return status.Errorf(codes.Internal, "%s: %v", action, err)
}

func actResponse(action string, res ui.ActResult, err error) (*uiv1.ActResult, error) {
	if err != nil {
		if !errors.Is(err, ui.ErrUnavailable) && !errors.Is(err, context.Canceled) &&
			!errors.Is(err, context.DeadlineExceeded) && res.HasPartial() {
			res.Error = err.Error()
			return wire.ToProtoActResult(res), nil
		}
		return nil, mapUIRunnerError(action, err)
	}
	return wire.ToProtoActResult(res), nil
}
