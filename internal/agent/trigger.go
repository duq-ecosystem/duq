package agent

import (
	"context"
	"strings"
)

// Trigger appends a fired time or connector-event trigger as an input of kind trigger, addressed to the owner in the
// default channel and deduplicated by origin (A-7).
func (a *Agent) Trigger(ctx context.Context, origin, id, name, prompt, payload string) error {
	if a.started == nil {
		return errNotStarted
	}
	if !strings.HasPrefix(origin, triggerOrigin) {
		origin = triggerOrigin + origin
	}
	in := a.started.place.input(kindTrigger, prompt)
	in.TriggerID = id
	in.TriggerName = name
	in.Payload = payload
	return a.ledger.put(ctx, origin, in)
}
