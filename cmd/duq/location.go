package main

import (
	"net/http"

	"github.com/duq-ecosystem/duq/internal/agent"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/identity/geocoder"
	"github.com/duq-ecosystem/duq/internal/tools"
)

func appendOwnerLocationTool(extra []tools.Tool, ids identity.Identity, locs identity.Locations, transport http.RoundTripper) (identity.Geocoder, []tools.Tool, error) {
	var geo identity.Geocoder
	if transport != nil {
		g, err := geocoder.New(transport)
		if err != nil {
			return nil, nil, err
		}
		geo = g
	}
	if locs == nil {
		if cast, ok := ids.(identity.Locations); ok {
			locs = cast
		}
	}
	if ids == nil || locs == nil {
		return geo, extra, nil
	}
	locTool, err := agent.NewOwnerLocation(ids, locs, geo)
	if err != nil {
		return nil, nil, err
	}
	return geo, append(extra, locTool), nil
}
