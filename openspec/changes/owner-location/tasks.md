# Tasks: Core Owner Geolocation (`owner-location`)

- [x] 1.1 Add migration `0028_owner_location.sql`, `identity.Location` / `Locations` / `Geocoder` in `internal/identity/location.go`, in-memory double + contract suite in `internal/identity/identitytest`, Postgres store in `internal/identity/postgres/location.go`, and keyless HTTP `internal/identity/geocoder` adapter.
- [x] 1.2 Add `channel.LocationInfo`, parse Telegram `Location`, `Venue`, and `EditedMessage` live-location updates in `internal/channel/telegram/receive.go`, and wire automatic owner location persistence (with silent live-edit updates) in `internal/agent/intake.go`.
- [x] 1.3 Implement the owner-only `owner_location` tool (`get`/`set`/`clear`), active-turn `[owner location: ...]` context header, `.golangci.yaml` depguard rules, and `cmd/duq` composition-root wiring, passing all unit, integration, spec, lint, and mutation checks within the 3-minute CI/CD limit.
