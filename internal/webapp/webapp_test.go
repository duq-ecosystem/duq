package webapp_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/webapp"
)

// Held by web/src/App.test.tsx Vitest suite:
// Pipeline: Every call carries the launch data
// Pipeline: A switch calls the method
// Pipeline: Removing asks first
// Pipeline: A server of the catalogue is labelled
// Pipeline: The key goes by its method
// Pipeline: A key being tried is seen
// Pipeline: The return from a sign-in reads the server again
// Pipeline: A press switches after the confirmation
func TestPipelineThePageIsInTheProgram(t *testing.T) {
	t.Parallel()
	h, err := webapp.Handler()
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "telegram-web-app.js") {
		t.Fatalf("GET / = %d %q, want 200 with telegram-web-app.js", rec.Code, rec.Body.String())
	}
}
