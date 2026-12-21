package api

import (
	"log/slog"
	"net/http"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
)

// Public returns the routes of the public listener of the public address publicURL: what the owner's browser
// and the authorization servers reach, and nothing else: the document of the client, which an installation without
// a public address does not serve, and the callback of signIns.
func Public(log *slog.Logger, publicURL string, signIns *manager.SignIns) http.Handler {
	mux := http.NewServeMux()
	if publicURL != "" {
		document := connectors.ClientDocument(publicURL)
		// The Client ID Metadata Document of Duq.
		mux.HandleFunc("GET /oauth/client.json", func(w http.ResponseWriter, r *http.Request) {
			writeJSON(log, w, r, http.StatusOK, document)
		})
	}
	mux.Handle("GET /oauth/callback", signIns)
	return mux
}
