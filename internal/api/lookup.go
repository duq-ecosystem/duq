package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/duq-ecosystem/duq/internal/nodes"
)

// informer is what the lookup asks of the nodes.
type informer interface {
	Info(ctx context.Context, name, requestID string) (nodes.Info, error)
}

type nodeInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type errorBody struct {
	Error string `json:"error"`
}

// lookup returns the handler that asks the node of known named in the path of the request for its information.
func lookup(known informer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name, err := nodes.ParseName(r.PathValue("name"))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, errorBody{err.Error()})
			return
		}
		info, err := known.Info(r.Context(), name.String(), requestID(w))
		var remote *nodes.RemoteError
		switch {
		case errors.Is(err, nodes.ErrNotConnected):
			writeJSON(w, http.StatusNotFound, errorBody{"node not found"})
		case errors.As(err, &remote):
			writeJSON(w, http.StatusBadGateway, errorBody{"node error: " + remote.Cause})
		case err != nil:
			writeJSON(w, http.StatusInternalServerError, errorBody{"node lookup failed"})
		default:
			writeJSON(w, http.StatusOK, nodeInfo{Name: info.Name, Version: info.Version})
		}
	}
}
