package main

import (
	"errors"
	"log/slog"
	"net/http"
	"regexp"

	"github.com/duq-ecosystem/duq/internal/nodes"
)

var nodeName = regexp.MustCompile(nodes.NamePattern)

// errInvalidNodeName is the error of a name outside the node name pattern.
var errInvalidNodeName = errors.New("invalid node name")

type lookupHandler struct {
	log   *slog.Logger
	nodes nodes.Nodes
}

type nodeInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type errorBody struct {
	Error string `json:"error"`
}

// ServeHTTP asks the node named in the path for its information.
func (h *lookupHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !nodeName.MatchString(name) {
		writeJSON(h.log, w, r, http.StatusBadRequest, errorBody{errInvalidNodeName.Error()})
		return
	}
	info, err := h.nodes.Info(r.Context(), name, requestID(r.Context()))
	var remote *nodes.RemoteError
	switch {
	case errors.Is(err, nodes.ErrNotConnected):
		writeJSON(h.log, w, r, http.StatusNotFound, errorBody{"node not found"})
		return
	case errors.As(err, &remote):
		writeJSON(h.log, w, r, http.StatusBadGateway, errorBody{"node error: " + remote.Cause})
		return
	case err != nil:
		// Only the end of the HTTP request's context is left: nobody waits for the answer.
		writeJSON(h.log, w, r, http.StatusInternalServerError, errorBody{err.Error()})
		return
	}
	writeJSON(h.log, w, r, http.StatusOK, nodeInfo{Name: info.Name, Version: info.Version})
}
