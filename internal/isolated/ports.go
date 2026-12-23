package isolated

import (
	"context"
	"encoding/json"
	"time"

	"github.com/duq-ecosystem/duq/internal/dialog"
)

// SessionStore persists bounded conversation histories for isolated sessions.
type SessionStore interface {
	GetSession(ctx context.Context, agent, branch, sessionID string) ([]dialog.Message, error)
	SaveSession(ctx context.Context, agent, branch, sessionID string, messages []dialog.Message, tokensIn int64) error
	DeleteSession(ctx context.Context, agent, branch, sessionID string) error
}

// ClaimResult reports the outcome of claiming an idempotency key.
type ClaimResult struct {
	State    string
	Response json.RawMessage
}

// Idempotency states stored for (agent, request_id).
const (
	IdempotencyClaimed  = "claimed"
	IdempotencyDone     = "done"
	IdempotencyInFlight = "running"
)

// IdempotencyStore ensures at-most-once execution for completed turns per (agent, request_id).
type IdempotencyStore interface {
	Claim(ctx context.Context, agent, requestID string, expiresAt time.Time) (ClaimResult, error)
	Complete(ctx context.Context, agent, requestID string, response json.RawMessage) error
	Release(ctx context.Context, agent, requestID string) error
}

// UsageRecord is one recorded model turn for usage aggregation.
type UsageRecord struct {
	Agent           string
	Branch          string
	Model           string
	InputTokens     int64
	OutputTokens    int64
	CacheReadTokens int64
	LatencyMS       int64
}

// UsageStore records and aggregates isolated-agent token usage.
type UsageStore interface {
	RecordUsage(ctx context.Context, rec UsageRecord) error
	QueryUsage(ctx context.Context, agent string, since time.Time) (UsageReport, error)
}
