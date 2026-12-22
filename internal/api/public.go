package api

import (
	"io"
	"log/slog"
	"net/http"
	"slices"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// SignIns are the sign-ins under way that the callback gives what the authorization server sent. Each method takes
// the sign-in of the state, once, and reports whether the state was known.
type SignIns interface {
	// Authorize gives the sign-in of the state the authorization.
	Authorize(state string, a connectors.Authorization) bool
	// Refuse gives the sign-in of the state the error code the authorization server sent, and returns the reason the
	// sign-in ends with.
	Refuse(state, code string) (reason string, known bool)
}

// Public returns the routes of the public listener of the public address publicURL, each request with its identifier:
// what the owner's browser and the authorization servers reach, and nothing else: the document of the client, which
// an installation without a public address does not serve, and the callback of signIns.
func Public(log *slog.Logger, publicURL string, signIns SignIns) http.Handler {
	mux := http.NewServeMux()
	if publicURL != "" {
		document := connectors.ClientDocument(publicURL)
		// The Client ID Metadata Document of Duq.
		mux.HandleFunc("GET "+connectors.ClientPath, func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusOK, document)
		})
	}
	mux.Handle("GET "+connectors.CallbackPath, callback(signIns))
	return withRequestID(log, mux, "")
}

// callback returns the handler of the callback of the sign-ins: it gives the sign-in of the state, once, what the
// authorization server sent, and tells the owner's browser where to go on.
func callback(signIns SignIns) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		state := q.Get("state")
		if code := q.Get("error"); code != "" {
			// The error codes of RFC 6749 §4.1.2.1; another error is not repeated to the owner.
			if !slices.Contains([]string{
				"invalid_request", "unauthorized_client", "access_denied", "unsupported_response_type", "invalid_scope",
				"server_error", "temporarily_unavailable",
			}, code) {
				code = "invalid_request"
			}
			if reason, known := signIns.Refuse(state, code); known {
				page(w, http.StatusOK, "Not signed in: "+reason+". Return to the chat with Duq.")
				return
			}
		} else if signIns.Authorize(state, connectors.Authorization{Code: q.Get("code"), State: state, Iss: q.Get("iss")}) {
			page(w, http.StatusOK, "Signed in. Return to the chat with Duq.")
			return
		}
		page(w, http.StatusNotFound, "This sign-in link is no longer good. Ask Duq to connect the server again.")
	}
}

// page answers the owner's browser with the status and the text; withRequestID logs a failed write.
func page(w http.ResponseWriter, status int, text string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	io.WriteString(w, text) //nolint:errcheck,gosec // withRequestID logs a failed write; G705: plain text the browser does not sniff.
}
