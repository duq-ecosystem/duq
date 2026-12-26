## MODIFIED Requirements

### Requirement: Cross-platform ambient Duck HUD and system tray in duq-node

`internal/node/host` and `internal/node/voice` SHALL serve a token-authenticated loopback HUD over HTTP and SSE (`127.0.0.1:0`), proxy `ClientService.ListActivity` (`conversationOnly: true`) with `Authorization: node <id-or-name>:<key>`, expose mute, Push-to-Talk, and pointer dragging via `node.VoiceController`, and render an English, draggable (`380x58` / `380x460`) Duck chat overlay and monochrome tray on Linux and Windows, falling back cleanly without a display.

#### Scenario: Pipeline: HUD loopback server enforces token auth, streams SSE state, and proxies unified history
- **WHEN** requests hit the loopback HUD server with an invalid token, then valid token for `/`, `/events`, `/action`, and `/history`
- **THEN** unauthenticated paths return 404/403, `/events` streams live `HudSnapshot` updates, `/action` triggers Push-to-Talk and Mute on `VoiceController`, and `/history` sends `Authorization: node <id-or-name>:<key>` and `conversationOnly: true` to `ClientService/ListActivity`

#### Scenario: Pipeline: Node HUD falls back cleanly in headless environments
- **WHEN** `duq-node` HUD desktop driver starts with empty `DISPLAY` and `WAYLAND_DISPLAY`
- **THEN** it runs headless without returning an error or panicking

#### Scenario: Pipeline: ListActivity filters conversation turns and resolves channel titles
- **GIVEN** journal turns containing silent `signal` feed polls, `turn.joined` turns, a delivered proactive `signal` turn, a `telegram` text turn, and a `node` (`laptop`, title `"Ноутбук"`) voice turn
- **WHEN** `clientStatus.Activity(ctx, limit, true)` is called
- **THEN** silent `signal` and `joined` turns are excluded across pages, the `telegram` and `Ноутбук` turns retain `Channel` and `Modality`, and the proactive `signal` turn includes only Duq's delivered answer
