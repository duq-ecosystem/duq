# Proposal: Core Owner Geolocation Storage, Telegram Location Intake & `owner_location` Tool

## Why

Duq had no persistent record of the owner's current physical location or local IANA timezone in its database (`users` only stored `language` and `voiceprint`), and the Telegram channel adapter dropped `Message.Location`, `Message.Venue`, and `EditedMessage` (`live_location`) updates as empty-text messages. As a result, location-dependent skills and scheduled triggers such as `morning-brief` relied on hardcoded city coordinates instead of querying the core's database or asking the owner to share their location when unknown.

## What Changes

- Add location columns (`location_lat`, `location_lon`, `location_accuracy_m`, `location_place`, `location_timezone`, `location_source`, `location_updated_at`) to `users` via migration `0028_owner_location.sql`, and declare `identity.Location`, `identity.Locations` (`GetLocation`, `SetLocation`, `ClearLocation`), and `identity.Geocoder` (`Reverse`, `Forward`) in `internal/identity` within `A-4` (`<= 5` methods per port interface).
- Implement `identity.Locations` in `internal/identity/postgres` and `internal/identity/identitytest` (with a shared contract test suite), and implement a keyless HTTP `identity.Geocoder` adapter in `internal/identity/geocoder` over an injected `http.RoundTripper` (Open-Meteo forward geocoding & `timezone=auto` + Nominatim reverse place naming).
- Extend `channel.Inbound` with `Location *LocationInfo` and parse `Message.Location`, `Message.Venue`, and `EditedMessage` live-location updates in `internal/channel/telegram`: an initial owner location pin updates the database (auto-resolving place and IANA timezone) and starts a turn so Duq acknowledges it, while background `live_location` edits update the database silently without starting turns.
- Add the owner-only static core tool `owner_location` (`get`, `set`, `clear`; `Consequences: false`) and inject `[owner location: ...]` metadata on the active owner/trigger turn when known without mutating earlier turns' prompt-cached messages.
