package webapp_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/webapp"
)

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
