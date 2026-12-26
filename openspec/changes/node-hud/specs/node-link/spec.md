## MODIFIED Requirements

### Requirement: The packages internal/node and cmd/duq-node

`internal/node` SHALL hold the node's application without importing `os`, `os/exec`, `net`, `syscall`, or core packages. `cmd/duq-node`, its one importer, SHALL hold the configuration, connection, and wiring, importing `internal/node`, `internal/node/host`, `internal/node/voice`, `internal/nodes`, `internal/environment`, `internal/programs`, `internal/release`, `internal/tunnel/tls`, and `internal/version`.

#### Scenario: Pipeline: The node's composition root imports nothing of the core
- **WHEN** a file of `cmd/duq-node` imports a package of `internal` other than those named here
- **THEN** the linter refuses it

#### Scenario: Pipeline: The node's composition root starts no program
- **WHEN** a file of `cmd/duq-node` imports `os/exec` or `net`
- **THEN** the linter refuses it

## ADDED Requirements

### Requirement: Every paired node has an immutable UUID, display title, and Duq-visible description

Every paired node and invite SHALL carry an immutable UUID `id`, optional `title`, and `description`. `nodes.Manager` SHALL generate and preserve `id`, resolve nodes by `name` or `id`, include them in `nodes_list`, and pass `DUQ_CLIENT_ORIGIN` and `DUQ_NODE_ID` on claim. `internal/agent` SHALL format `Parts.NodeLabel` in `[channel: node/<name> (...), modality: voice]`.

#### Scenario: Pipeline: Node invite generates immutable UUID, persists description, and resolves by ID or name
- **WHEN** `nodes.Manager.Invite` creates an invite with a title and description, `Claim` runs, `SetMeta` updates description, and `Rename`/`Remove` is called with the node's UUID
- **THEN** `InviteOffer.ID` is a valid UUID preserved across reinstalls, `Claim` outputs `DUQ_CLIENT_ORIGIN` and `DUQ_NODE_ID`, `nodes_list` shows `id`, `title`, and `description`, and UUID lookups resolve to the node

#### Scenario: Pipeline: Agent turn metadata includes node title and description
- **GIVEN** an `agent.Agent` configured with `NodeLabel` returning `"Ноутбук — Рабочий ноутбук"` for `"laptop"`
- **WHEN** a voice turn arrives from `node: "laptop"`
- **THEN** `messageSeen()` formats `[channel: node/laptop (Ноутбук — Рабочий ноутбук), modality: voice]`

### Requirement: Cross-platform ambient Duck HUD and system tray in duq-node

`internal/node/host` and `internal/node/voice` SHALL serve a token-authenticated loopback HUD over HTTP and SSE (`127.0.0.1:0`), proxy `ClientService.ListActivity` with `Authorization: node <id-or-name>:<key>`, expose mute and Push-to-Talk via `node.VoiceController`, and render a non-focus-stealing Duck overlay and tray on Linux and Windows, falling back to headless mode without a display.

#### Scenario: Pipeline: HUD loopback server enforces token auth, streams SSE state, and proxies unified history
- **WHEN** requests hit the loopback HUD server with an invalid token, then valid token for `/`, `/events`, `/action`, and `/history`
- **THEN** unauthenticated paths return 404/403, `/events` streams live `HudSnapshot` updates, `/action` triggers Push-to-Talk and Mute on `VoiceController`, and `/history` sends `Authorization: node <id-or-name>:<key>` to `ClientService/ListActivity`

#### Scenario: Pipeline: Node HUD falls back cleanly in headless environments
- **WHEN** `duq-node` HUD desktop driver starts with empty `DISPLAY` and `WAYLAND_DISPLAY`
- **THEN** it runs headless without returning an error or panicking
