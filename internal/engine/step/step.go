// Package step is what every engine adapter shares of a step: its bound in time, and what the model has written so
// far.
package step

import (
	"context"
	"errors"
	"time"

	"github.com/duq-ecosystem/duq/internal/engine"
)

// Timed runs step within timeout. A step that fails once the time limit has ended returns engine.ErrTimeout, unless
// its caller stopped it (engine.Stopped). The error of a step that fails is joined with the error of stop, when it is
// set, which stops what the step left running.
func Timed[T any](ctx context.Context, timeout time.Duration, step func(context.Context) (T, error), stop func() error) (T, error) {
	limited, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := step(limited)
	if err == nil && limited.Err() == nil {
		return out, nil
	}
	if limited.Err() != nil {
		err = engine.Stopped(ctx, engine.ErrTimeout)
	}
	if stop != nil {
		err = errors.Join(err, stop())
	}
	var none T
	return none, err
}
