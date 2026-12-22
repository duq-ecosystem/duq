package api

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Pipeline: A handler flushes through the identifier of its request.
func TestAHandlerFlushesThroughTheIdentifierOfItsRequest(t *testing.T) {
	t.Parallel()
	var log bytes.Buffer
	flushed := false
	h := withRequestID(slog.New(slog.NewJSONHandler(&log, nil)), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		f, ok := w.(http.Flusher)
		if flushed = ok; ok {
			f.Flush()
		}
	}), "")
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/stream", nil))

	if !flushed || !rec.Flushed || rec.Code != http.StatusAccepted {
		t.Errorf("the handler flushed %t, the response %t with %d; want true, true with 202", flushed, rec.Flushed, rec.Code)
	}
	if got := strings.Count(log.String(), `"msg":"http request"`); got != 1 || !strings.Contains(log.String(), `"status":202`) {
		t.Errorf("logged %q; want one http request line with the status 202", log.String())
	}
}
