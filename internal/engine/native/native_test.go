package native

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine"
)

func TestEngineReportsAnAnswerWithoutUsage(t *testing.T) {
	var resp completionResponse
	if err := json.Unmarshal([]byte(`{"choices":[{"message":{"content":"pong"},"finish_reason":"stop"}]}`), &resp); err != nil {
		t.Fatal(err)
	}
	if _, err := resp.reply(); !errors.Is(err, engine.ErrNoUsage) {
		t.Fatalf("reply returned %v, want %v", err, engine.ErrNoUsage)
	}
}
