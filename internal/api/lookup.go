package api

import (
	"errors"
	"net/http"

	"github.com/duq-ecosystem/duq/internal/nest"
	"github.com/duq-ecosystem/duq/internal/nodes"
)

type nestInfo struct {
	Version string `json:"version"`
}

type nodeInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type errorBody struct {
	Error string `json:"error"`
}

func lookupNest(n nest.Nest) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if n == nil {
			writeJSON(w, http.StatusServiceUnavailable, errorBody{"nest not connected"})
			return
		}
		version, err := n.Version(r.Context(), w.Header().Get(requestIDHeader))
		var remote *nest.RemoteError
		switch {
		case errors.Is(err, nest.ErrNotConnected):
			writeJSON(w, http.StatusServiceUnavailable, errorBody{"nest not connected"})
		case errors.As(err, &remote):
			writeJSON(w, http.StatusBadGateway, errorBody{"nest error: " + remote.Cause})
		case err != nil:
			writeJSON(w, http.StatusInternalServerError, errorBody{"nest lookup failed"})
		default:
			writeJSON(w, http.StatusOK, nestInfo{Version: version})
		}
	}
}

// lookup returns the handler that asks the node of known named in the path of the request for its version.
func lookup(known nodes.Nodes) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name, err := nodes.ParseName(r.PathValue("name"))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, errorBody{err.Error()})
			return
		}
		version, err := known.Version(r.Context(), name, w.Header().Get(requestIDHeader))
		var remote *nodes.RemoteError
		switch {
		case errors.Is(err, nodes.ErrNotConnected):
			writeJSON(w, http.StatusNotFound, errorBody{"node not found"})
		case errors.As(err, &remote):
			writeJSON(w, http.StatusBadGateway, errorBody{"node error: " + remote.Cause})
		case err != nil:
			writeJSON(w, http.StatusInternalServerError, errorBody{"node lookup failed"})
		default:
			writeJSON(w, http.StatusOK, nodeInfo{Name: name.String(), Version: version})
		}
	}
}
