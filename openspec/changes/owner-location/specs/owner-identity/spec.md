## ADDED Requirements

### Requirement: Duq persists the owner's current location and timezone
The core SHALL persist a user's current geographic coordinates (`latitude`, `longitude`, optional `accuracy_meters`), human-readable `place`, IANA `timezone`, `source`, and `updated_at` timestamp in Postgres behind `identity.Locations`, refusing out-of-range coordinates or invalid IANA timezones with `identity.ErrInvalidLocation`.

#### Scenario: Pipeline: Owner location persists across set, get, and clear
- **GIVEN** a paired owner in `identity.Locations`
- **WHEN** a valid location fix is stored, read back, updated, and cleared (and out-of-range coordinates or invalid timezones are attempted)
- **THEN** `GetLocation` reflects each stored state, `ClearLocation` removes it, and invalid fixes fail with `identity.ErrInvalidLocation`

### Requirement: Owner Telegram location pins update the database and live edits stay silent
When the owner sends a location or venue pin in Telegram, the core SHALL enrich missing `place` and `timezone` via `identity.Geocoder`, store the fix, and start a turn; periodic `edited_message` live-location updates from the owner SHALL update the stored fix silently without starting turns, while non-owner pins SHALL NOT overwrite the owner's location.

#### Scenario: Pipeline: Telegram location pins start an owner turn while live location edits update silently
- **GIVEN** a paired owner in Telegram and a configured `Locations` store and `Geocoder`
- **WHEN** the owner sends a Telegram location pin and then Telegram delivers `edited_message` live-location coordinate updates
- **THEN** the initial pin stores the enriched location and starts one turn, while the `edited_message` live-location updates overwrite the stored coordinates silently without appending new turns

### Requirement: The owner_location tool manages the owner's location on owner and trigger turns
The core SHALL offer the static tool `owner_location` (`get`, `set`, `clear`, `Consequences: false`) on owner and trigger turns only, geocoding place queries or coordinates via `identity.Geocoder`, and SHALL include `[owner location: ...]` on the active turn when set without mutating earlier prompt-cached turns.

#### Scenario: Pipeline: Owner location tool geocodes queries and coordinates and remains hidden from non-owners
- **GIVEN** an agent wired with `owner_location`, `Locations`, and `Geocoder`
- **WHEN** an owner or trigger turn calls `owner_location` (`get`, `set` by query or coordinates, `clear`) and a non-owner group participant turn lists tools
- **THEN** `owner_location` reads, geocodes, stores, and clears the owner's location on owner and trigger turns, injects `[owner location: ...]` on the active turn when set, and is absent from non-owner turns
