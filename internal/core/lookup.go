package core

import (
	"errors"
	"log/slog"
	"net/http"
	"regexp"

	"github.com/nats-io/nats.go"

	"github.com/duq-ecosystem/duq/internal/bus"
	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
)

var nodeName = regexp.MustCompile(bus.NodeNamePattern)

type lookupHandler struct {
	log *slog.Logger
	nc  *nats.Conn
}

type nodeInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type errorBody struct {
	Error string `json:"error"`
}

// ServeHTTP asks the node named in the path for its information over the bus.
func (h *lookupHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !nodeName.MatchString(name) {
		writeJSON(h.log, w, r, http.StatusBadRequest, errorBody{"invalid node name"})
		return
	}
	if !h.nc.IsConnected() {
		writeJSON(h.log, w, r, http.StatusServiceUnavailable, errorBody{"bus not connected"})
		return
	}
	var info nodev1.InfoResponse
	err := bus.Request(r.Context(), h.nc, bus.NodeInfoSubject(name), requestID(r.Context()), &nodev1.InfoRequest{}, &info)
	var remote *bus.RemoteError
	var decode *bus.DecodeError
	switch {
	case err == nil:
		writeJSON(h.log, w, r, http.StatusOK, nodeInfo{Name: info.GetName(), Version: info.GetVersion()})
	case errors.Is(err, nats.ErrNoResponders):
		writeJSON(h.log, w, r, http.StatusNotFound, errorBody{"node not found"})
	case errors.As(err, &remote):
		writeJSON(h.log, w, r, http.StatusBadGateway, errorBody{"node error: " + remote.Cause})
	case errors.As(err, &decode):
		writeJSON(h.log, w, r, http.StatusBadGateway, errorBody{"invalid node reply: " + decode.Err.Error()})
	default:
		writeJSON(h.log, w, r, http.StatusServiceUnavailable, errorBody{"bus request failed: " + err.Error()})
	}
}
