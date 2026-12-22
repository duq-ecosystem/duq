package agent

import (
	"context"
	"crypto/rand"

	"github.com/duq-ecosystem/duq/internal/dialog"
)

// Notify appends the text as an input of the kind notice, addressed to the owner's account in the default channel,
// with an origin of its own: the model answers it in a turn as any input. It returns the journal's error, and before
// Start has returned errNotStarted.
func (a *Agent) Notify(ctx context.Context, text string) error {
	if a.started == nil {
		return errNotStarted
	}
	at := a.started.place
	return a.ledger.put(ctx, noticeOrigin+rand.Text(), inputData{
		Kind: kindNotice, Channel: at.channel, Address: at.address, User: at.owner,
		Message: dialog.TextMessage(dialog.User, text),
	})
}
