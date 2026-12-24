package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
)

// Signal appends an external MCP connector resource update as an input of kind signal, deduplicated by Origin (A-7).
func (a *Agent) Signal(ctx context.Context, connector, uri, content string) error {
	if a.started == nil {
		return errNotStarted
	}
	sum := sha256.Sum256([]byte(content))
	origin := signalOrigin + connector + ":" + uri + ":" + hex.EncodeToString(sum[:8])
	in := a.started.place.input(kindSignal, content)
	in.Connector = connector
	in.URI = uri
	return a.ledger.put(ctx, origin, in)
}
