package host

import (
	"context"
	"time"
)

// Default supervisor restart delays after clean upgrade exit vs failure.
const (
	SuperviseUpgradeDelay = 250 * time.Millisecond
	SuperviseFailureDelay = 2 * time.Second
)

// SuperviseLoop runs runChild repeatedly until ctx is canceled, pausing upgradeDelay after a clean exit or failureDelay
// after an error.
func SuperviseLoop(ctx context.Context, upgradeDelay, failureDelay time.Duration, runChild func(context.Context) error) {
	for {
		if ctx.Err() != nil {
			return
		}
		err := runChild(ctx)
		if ctx.Err() != nil {
			return
		}
		delay := upgradeDelay
		if err != nil {
			delay = failureDelay
		}
		waitCtx, cancel := context.WithTimeout(ctx, delay)
		<-waitCtx.Done()
		cancel()
	}
}
