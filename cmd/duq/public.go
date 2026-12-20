package main

import (
	"log/slog"
	"net/http"
)

// publicRoutes returns the routes of the public listener of the public address publicURL: what the owner's browser
// and the authorization servers reach, and nothing else. Without a public address it has no route.
func publicRoutes(log *slog.Logger, publicURL string) *http.ServeMux {
	mux := http.NewServeMux()
	if publicURL != "" {
		mux.Handle("GET /oauth/client.json", &clientHandler{log: log, document: clientDocumentOf(publicURL)})
	}
	return mux
}

// clientDocument is the Client ID Metadata Document of Duq: the client an authorization server knows Duq as.
type clientDocument struct {
	ClientID                string   `json:"client_id"`
	ClientName              string   `json:"client_name"`
	RedirectURIs            []string `json:"redirect_uris"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
}

// clientDocumentOf returns the Client ID Metadata Document of Duq at the public address publicURL: a public client
// that signs in by the authorization code and keeps its sign-in by a refresh token.
func clientDocumentOf(publicURL string) clientDocument {
	return clientDocument{
		ClientID:                publicURL + "/oauth/client.json",
		ClientName:              "Duq",
		RedirectURIs:            []string{publicURL + "/oauth/callback"},
		GrantTypes:              []string{"authorization_code", "refresh_token"},
		ResponseTypes:           []string{"code"},
		TokenEndpointAuthMethod: "none",
	}
}

// clientHandler serves the Client ID Metadata Document of Duq.
type clientHandler struct {
	log      *slog.Logger
	document clientDocument
}

func (h *clientHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	writeJSON(h.log, w, r, http.StatusOK, h.document)
}
