package integration

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/channel/telegram"
)

func TestTheCredentialCheckOfAnUnreachableTelegramIsAnError(t *testing.T) {
	t.Parallel()
	address := "http://127.0.0.1:" + closedPort(t)
	credential := telegram.Adapter().Install.Credential
	value := func(_ context.Context, key string) (string, error) {
		if key != "DUQ_TELEGRAM_API_URL" {
			t.Errorf("the check asked for %s", key)
		}
		return address, nil
	}
	problem, err := credential.Check(t.Context(), "1:"+strings.Repeat("a", 35), value, http.DefaultTransport)
	if err == nil || problem != "" {
		t.Fatalf("Check returned %q and %v, want no line and an error", problem, err)
	}
}
