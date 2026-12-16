package claude

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine"
)

func TestEngineReportsAnAnswerWithoutUsage(t *testing.T) {
	var line outputLine
	if err := json.Unmarshal([]byte(`{"type":"result","result":"pong","stop_reason":"end_turn","session_id":"s"}`), &line); err != nil {
		t.Fatal(err)
	}
	if _, err := line.outcome(""); !errors.Is(err, engine.ErrNoUsage) {
		t.Fatalf("outcome returned %v, want %v", err, engine.ErrNoUsage)
	}
}
