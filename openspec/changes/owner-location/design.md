# Design: Core Owner Geolocation (`owner-location`)

## Port & Persistence (`A-2`, `A-3`, `A-4`, `A-6`)

- `identity.Identity` already holds five methods (`A-4` cap). We add `identity.Locations` (three methods: `GetLocation`, `SetLocation`, `ClearLocation`) and `identity.Geocoder` (two methods: `Reverse`, `Forward`) in `internal/identity/location.go` importing the standard library (`time`, `math`, `time/tzdata`) only.
- `ValidateLocation` rejects `NaN`/`Inf`, latitudes outside `[-90, 90]`, longitudes outside `[-180, 180]`, negative accuracy, and non-empty timezones rejected by `time.LoadLocation`.
- `internal/migrations/0028_owner_location.sql` adds nullable coordinates/timestamp and defaulted text columns directly to `users`. `location_lat IS NOT NULL AND location_lon IS NOT NULL` indicates a stored fix.
- `internal/identity/geocoder` implements `identity.Geocoder` using an injected `http.RoundTripper` (no `http.DefaultTransport` / `http.DefaultClient` per `A-3`):
  - `Forward(ctx, query)` queries Open-Meteo Geocoding (`https://geocoding-api.open-meteo.com/v1/search`) returning `Latitude`, `Longitude`, canonical `Place` (`"<Name>, <Country>"`), and `Timezone`.
  - `Reverse(ctx, lat, lon)` resolves IANA `Timezone` via Open-Meteo (`timezone=auto`) and human-readable `Place` via Nominatim (`/reverse?format=jsonv2&zoom=10`), degrading gracefully if either lookup fails so raw coordinates are still persisted.

## Channel Intake & Prompt-Cache Safety

- `channel.LocationInfo` carries `Latitude`, `Longitude`, `AccuracyMeters`, `Live`, `LiveEdit`, `Title`, and `Address`.
- `internal/channel/telegram` polls `"edited_message"` alongside `"message"`, ignoring non-location edits and tagging edited live-location fixes with `Live: true, LiveEdit: true` and unique `Inbound.ID` (`<chat>/<msg>/live:<update_id>`).
- In `internal/agent/intake.go`:
  - When `byOwner && m.Location != nil`, `noteOwnerLocation` resolves missing `Place`/`Timezone` via `Geocoder.Reverse` (preserving prior `Place`/`Timezone` on network failure only when within `5 km` of the prior fix; clearing stale `Place`/`Timezone` beyond `5 km`) and persists to `Locations.SetLocation`.
  - When `m.Location.LiveEdit && m.Text == ""`, intake returns `nil` immediately after updating `Locations` so periodic background GPS ticks do not burn model turns.
  - Otherwise, an initial owner location pin without caption synthesizes `[location shared: ...]` turn text instead of replying `Only text messages are supported.`.
- In `internal/agent/context.go`, `[owner location: ...]` is emitted only on the active turn's message (and trigger turns) when a stored location exists, keeping historical turns byte-identical for provider prompt caching.
