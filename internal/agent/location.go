package agent

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/toolschema"
)

const (
	ownerLocationTool        = "owner_location"
	ownerLocationMark        = "owner location: "
	ownerLocationDescription = "Read, update, or clear the owner's current physical location and IANA timezone stored in Duq's database. Use action=\"get\" before weather, local time, or location-dependent skills; if unknown, ask the owner to drop a location pin in Telegram or tell you their city, and save it with action=\"set\" (by query or latitude/longitude)."
	reusePlaceRadiusMeters   = 500.0
	stalePlaceRadiusMeters   = 5000.0
)

type ownerLocationArgs struct {
	Action         string   `json:"action" jsonschema:"Action to perform: get, set, or clear"`
	Query          string   `json:"query,omitempty" jsonschema:"Human-readable city or place query for set (e.g. \"São Paulo, Brazil\") when coordinates are not provided"`
	Latitude       *float64 `json:"latitude,omitempty" jsonschema:"WGS84 latitude in [-90, 90] for set"`
	Longitude      *float64 `json:"longitude,omitempty" jsonschema:"WGS84 longitude in [-180, 180] for set"`
	AccuracyMeters *float64 `json:"accuracy_meters,omitempty" jsonschema:"Optional horizontal accuracy in meters (>= 0) for set"`
	Place          string   `json:"place,omitempty" jsonschema:"Optional human-readable city or address override for set"`
	Timezone       string   `json:"timezone,omitempty" jsonschema:"Optional IANA timezone override for set (e.g. America/Sao_Paulo)"`
}

type ownerLocationResponse struct {
	Known          bool    `json:"known"`
	Cleared        bool    `json:"cleared,omitempty"`
	Latitude       float64 `json:"latitude,omitempty"`
	Longitude      float64 `json:"longitude,omitempty"`
	AccuracyMeters float64 `json:"accuracy_meters,omitempty"`
	Place          string  `json:"place,omitempty"`
	Timezone       string  `json:"timezone,omitempty"`
	Source         string  `json:"source,omitempty"`
	UpdatedAt      string  `json:"updated_at,omitempty"`
	Hint           string  `json:"hint,omitempty"`
}

// NewOwnerLocation returns the owner-only owner_location tool (Consequences: false) over ids, locs, and optional geo.
func NewOwnerLocation(ids identity.Identity, locs identity.Locations, geo identity.Geocoder) (tools.Tool, error) {
	if ids == nil {
		return tools.Tool{}, errors.New("agent: no identity")
	}
	if locs == nil {
		return tools.Tool{}, errors.New("agent: no locations")
	}
	schema, err := toolschema.For[ownerLocationArgs]()
	if err != nil {
		return tools.Tool{}, err
	}
	ol := ownerLocation{identity: ids, locations: locs, geocoder: geo, schema: schema}
	return tools.Tool{
		Name:        ownerLocationTool,
		Description: ownerLocationDescription,
		InputSchema: schema,
		Bounded:     true,
		Call:        ol.call,
	}, nil
}

type ownerLocation struct {
	identity  identity.Identity
	locations identity.Locations
	geocoder  identity.Geocoder
	schema    json.RawMessage
}

func locationToolErr(msg string) tools.Result {
	return tools.Result{Content: ownerLocationTool + ": " + msg, IsError: true}
}

func marshalLocationResp(resp ownerLocationResponse) (tools.Result, error) {
	raw, err := json.Marshal(resp)
	if err != nil {
		return tools.Result{}, err
	}
	return tools.Result{Content: string(raw)}, nil
}

func toLocationResponse(loc identity.Location) ownerLocationResponse {
	var updated string
	if !loc.UpdatedAt.IsZero() {
		updated = loc.UpdatedAt.UTC().Format(time.RFC3339)
	}
	return ownerLocationResponse{
		Known:          true,
		Latitude:       loc.Latitude,
		Longitude:      loc.Longitude,
		AccuracyMeters: loc.AccuracyMeters,
		Place:          loc.Place,
		Timezone:       loc.Timezone,
		Source:         loc.Source,
		UpdatedAt:      updated,
	}
}

func (o ownerLocation) ownerID(ctx context.Context) (string, error) {
	owner, _, ok, err := o.identity.Owner(ctx)
	if err != nil {
		return "", err
	}
	if !ok || owner.ID == "" {
		return "", errNoOwner
	}
	return owner.ID, nil
}

func (o ownerLocation) call(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
	var args ownerLocationArgs
	reason, err := toolschema.Decode(ownerLocationTool, o.schema, raw, &args)
	if err != nil {
		return tools.Result{}, err
	}
	if reason != "" {
		return tools.Result{Content: reason, IsError: true}, nil
	}
	ownerID, err := o.ownerID(ctx)
	if err != nil {
		return tools.Result{}, err
	}
	switch args.Action {
	case "get":
		return o.get(ctx, ownerID)
	case "set":
		return o.set(ctx, ownerID, args)
	case "clear":
		return o.clear(ctx, ownerID)
	default:
		return locationToolErr(fmt.Sprintf("unsupported action %q (use get, set, or clear)", args.Action)), nil
	}
}

func (o ownerLocation) get(ctx context.Context, ownerID string) (tools.Result, error) {
	loc, ok, err := o.locations.GetLocation(ctx, ownerID)
	if err != nil {
		return tools.Result{}, err
	}
	if !ok {
		return marshalLocationResp(ownerLocationResponse{
			Known: false,
			Hint:  "No owner location is stored yet. Ask the owner to drop a location pin in Telegram or state their current city, then save it with owner_location(action=\"set\", ...).",
		})
	}
	return marshalLocationResp(toLocationResponse(loc))
}

func (o ownerLocation) clear(ctx context.Context, ownerID string) (tools.Result, error) {
	if err := o.locations.ClearLocation(ctx, ownerID); err != nil {
		return tools.Result{}, err
	}
	return marshalLocationResp(ownerLocationResponse{Known: false, Cleared: true})
}

func (o ownerLocation) set(ctx context.Context, ownerID string, args ownerLocationArgs) (tools.Result, error) {
	loc, errMsg := o.resolveSetArgs(ctx, args)
	if errMsg != "" {
		return locationToolErr(errMsg), nil
	}
	loc.Source = "owner_tool"
	loc.UpdatedAt = time.Now().UTC()
	if err := o.locations.SetLocation(ctx, ownerID, loc); err != nil {
		if errors.Is(err, identity.ErrInvalidLocation) {
			return locationToolErr(err.Error()), nil
		}
		return tools.Result{}, err
	}
	saved, ok, err := o.locations.GetLocation(ctx, ownerID)
	if err != nil {
		return tools.Result{}, err
	}
	if !ok {
		saved = loc
	}
	return marshalLocationResp(toLocationResponse(saved))
}

func (o ownerLocation) resolveSetArgs(ctx context.Context, args ownerLocationArgs) (identity.Location, string) {
	if (args.Latitude == nil) != (args.Longitude == nil) {
		return identity.Location{}, "provide both latitude and longitude together, or pass query"
	}
	if args.Latitude != nil && args.Longitude != nil {
		return o.resolveCoordinateArgs(ctx, args), ""
	}
	query := strings.TrimSpace(args.Query)
	if query == "" {
		return identity.Location{}, "provide either query (city/place name) or latitude and longitude"
	}
	if o.geocoder == nil {
		return identity.Location{}, "geocoder is not configured; provide explicit latitude and longitude"
	}
	loc, err := o.geocoder.Forward(ctx, query)
	if err != nil {
		return identity.Location{}, fmt.Sprintf("could not geocode %q: %v", query, err)
	}
	return applyOptionalOverrides(loc, args), ""
}

func (o ownerLocation) resolveCoordinateArgs(ctx context.Context, args ownerLocationArgs) identity.Location {
	loc := identity.Location{
		Latitude:  *args.Latitude,
		Longitude: *args.Longitude,
		Place:     strings.TrimSpace(args.Place),
		Timezone:  strings.TrimSpace(args.Timezone),
	}
	if args.AccuracyMeters != nil {
		loc.AccuracyMeters = *args.AccuracyMeters
	}
	if (loc.Place == "" || loc.Timezone == "") && o.geocoder != nil {
		if revPlace, revTZ, err := o.geocoder.Reverse(ctx, loc.Latitude, loc.Longitude); err == nil {
			loc.Place = cmp.Or(loc.Place, revPlace)
			loc.Timezone = cmp.Or(loc.Timezone, revTZ)
		}
	}
	return loc
}

func applyOptionalOverrides(loc identity.Location, args ownerLocationArgs) identity.Location {
	if args.AccuracyMeters != nil {
		loc.AccuracyMeters = *args.AccuracyMeters
	}
	if p := strings.TrimSpace(args.Place); p != "" {
		loc.Place = p
	}
	if tz := strings.TrimSpace(args.Timezone); tz != "" {
		loc.Timezone = tz
	}
	return loc
}

func (in *intake) applyInboundLocation(ctx context.Context, user identity.User, byOwner bool, m *channel.Inbound) (bool, error) {
	if m.Location == nil {
		return false, nil
	}
	saved, hasSaved, err := in.noteOwnerLocation(ctx, user, byOwner, m.Location)
	if err != nil {
		return false, err
	}
	if m.Location.LiveEdit && strings.TrimSpace(m.Text) == "" {
		return true, nil
	}
	m.Text = formatInboundLocationText(m.Text, m.Location, saved, hasSaved)
	return false, nil
}

func (in *intake) noteOwnerLocation(ctx context.Context, user identity.User, byOwner bool, info *channel.LocationInfo) (identity.Location, bool, error) {
	if !byOwner || info == nil || in.locations == nil || user.ID == "" {
		return identity.Location{}, false, nil
	}
	loc := buildInboundLocation(info)
	in.enrichInboundLocation(ctx, user.ID, &loc)
	if err := in.locations.SetLocation(ctx, user.ID, loc); err != nil {
		if errors.Is(err, identity.ErrInvalidLocation) {
			in.log.Warn("ignored invalid inbound owner location", "error", err)
			return identity.Location{}, false, nil
		}
		return identity.Location{}, false, err
	}
	return loc, true, nil
}

func buildInboundLocation(info *channel.LocationInfo) identity.Location {
	source := "telegram_pin"
	if info.Live || info.LiveEdit {
		source = "telegram_live"
	}
	return identity.Location{
		Latitude:       info.Latitude,
		Longitude:      info.Longitude,
		AccuracyMeters: max(info.AccuracyMeters, 0),
		Place:          formatVenueLabel(info.Title, info.Address),
		Source:         source,
		UpdatedAt:      time.Now().UTC(),
	}
}

func formatVenueLabel(title, addr string) string {
	t, a := strings.TrimSpace(title), strings.TrimSpace(addr)
	switch {
	case t != "" && a != "":
		return t + ", " + a
	case t != "":
		return t
	default:
		return a
	}
}

func (in *intake) enrichInboundLocation(ctx context.Context, userID string, loc *identity.Location) {
	prev, hadPrev, dist := in.previousLocationDistance(ctx, userID, loc.Latitude, loc.Longitude)
	if hadPrev && dist < reusePlaceRadiusMeters && prev.Place != "" && prev.Timezone != "" {
		loc.Place = cmp.Or(loc.Place, prev.Place)
		loc.Timezone = cmp.Or(loc.Timezone, prev.Timezone)
		return
	}
	in.reverseEnrichLocation(ctx, loc)
	if hadPrev && dist < stalePlaceRadiusMeters {
		loc.Place = cmp.Or(loc.Place, prev.Place)
		loc.Timezone = cmp.Or(loc.Timezone, prev.Timezone)
	}
}

func (in *intake) previousLocationDistance(ctx context.Context, userID string, lat, lon float64) (identity.Location, bool, float64) {
	prev, ok, err := in.locations.GetLocation(ctx, userID)
	if err != nil || !ok {
		return identity.Location{}, false, 0
	}
	return prev, true, identity.DistanceMeters(prev.Latitude, prev.Longitude, lat, lon)
}

func (in *intake) reverseEnrichLocation(ctx context.Context, loc *identity.Location) {
	if (loc.Place != "" && loc.Timezone != "") || in.geocoder == nil {
		return
	}
	revPlace, revTZ, err := in.geocoder.Reverse(ctx, loc.Latitude, loc.Longitude)
	if err != nil {
		return
	}
	loc.Place = cmp.Or(loc.Place, revPlace)
	loc.Timezone = cmp.Or(loc.Timezone, revTZ)
}

func formatInboundLocationText(caption string, info *channel.LocationInfo, saved identity.Location, hasSaved bool) string {
	if info == nil {
		return caption
	}
	var place, tz string
	if hasSaved {
		place = saved.Place
		tz = saved.Timezone
	} else {
		place = formatVenueLabel(info.Title, info.Address)
	}
	header := formatLocationSummary("location shared: ", info.Latitude, info.Longitude, place, tz, time.Time{})
	if strings.TrimSpace(caption) == "" {
		return header
	}
	return header + "\n" + caption
}

func formatOwnerLocationHeader(loc identity.Location) string {
	return formatLocationSummary(ownerLocationMark, loc.Latitude, loc.Longitude, loc.Place, loc.Timezone, loc.UpdatedAt) + "\n"
}

func formatLocationSummary(prefix string, lat, lon float64, place, tz string, updatedAt time.Time) string {
	var details []string
	details = append(details, fmt.Sprintf("lat=%.6f, lon=%.6f", lat, lon))
	if tz != "" {
		details = append(details, "timezone="+tz)
	}
	if !updatedAt.IsZero() {
		details = append(details, "updated="+updatedAt.UTC().Format(time.RFC3339))
	}
	inner := strings.Join(details, ", ")
	if place != "" {
		return fmt.Sprintf("[%s%s (%s)]", prefix, place, inner)
	}
	return fmt.Sprintf("[%s%s]", prefix, inner)
}

func (tr *turns) withOwnerLocation(ctx context.Context, t *turn, req engine.Request) engine.Request {
	if !t.isOwnerTurn() || tr.locations == nil || tr.place.owner == "" || len(req.Messages) == 0 {
		return req
	}
	loc, ok, err := tr.locations.GetLocation(ctx, tr.place.owner)
	if err != nil || !ok {
		return req
	}
	lastIdx := len(req.Messages) - 1
	last := req.Messages[lastIdx]
	if last.Role != dialog.User {
		return req
	}
	msgs := slices.Clone(req.Messages)
	msgs[lastIdx] = prependTextHeader(last, formatOwnerLocationHeader(loc))
	req.Messages = msgs
	return req
}

func prependTextHeader(msg dialog.Message, header string) dialog.Message {
	if len(msg.Parts) == 0 {
		return dialog.TextMessage(msg.Role, strings.TrimSuffix(header, "\n"))
	}
	parts := slices.Clone(msg.Parts)
	for i, p := range parts {
		if p.Type == dialog.Text {
			parts[i].Content = header + p.Content
			return dialog.Message{Role: msg.Role, Parts: parts}
		}
	}
	parts = append([]dialog.Part{{Type: dialog.Text, Content: strings.TrimSuffix(header, "\n")}}, parts...)
	return dialog.Message{Role: msg.Role, Parts: parts}
}
