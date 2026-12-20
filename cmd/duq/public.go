package main

import (
	"log/slog"
	"net/http"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/mcp"
)

// publicRoutes returns the routes of the public listener of the public address publicURL: what the owner's browser
// and the authorization servers reach, and nothing else: the document of the client, which an installation without
// a public address does not serve, and the callback of signIns.
func publicRoutes(log *slog.Logger, publicURL string, signIns *connectors.SignIns) *http.ServeMux {
	mux := http.NewServeMux()
	if publicURL != "" {
		mux.Handle("GET /oauth/client.json", &clientHandler{log: log, document: connectors.ClientDocument(publicURL)})
	}
	mux.Handle("GET /oauth/callback", signIns)
	return mux
}

// clientHandler serves the Client ID Metadata Document of Duq.
type clientHandler struct {
	log      *slog.Logger
	document mcp.ClientMetadata
}

func (h *clientHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	writeJSON(h.log, w, r, http.StatusOK, h.document)
}
