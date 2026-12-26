# Change: node-hud

## Why

Paired client nodes (`duq-node`) need a clearer identity, unified client access, and a lightweight ambient desktop interface so the owner can see live voice states and interact with Duq naturally from Linux and Windows without a heavy desktop app:

1. **Node identity (`UUID + title + description`):** Today nodes only have a technical slug `name` and an optional `title`. Duq's model does not know what each device is, where it is located, or what it is used for, and nodes lack an immutable UUID identifier.
2. **Paired-node `ClientService` access (`A-26`):** Under Clean Architecture / Interface Segregation, `duq-node` is both a device tunnel (`:9090`) and a client of Duq (`:443`). Authenticating paired nodes on `ClientService` lets the node fetch compact unified conversation history (`ListActivity`) and status (`GetStatus`) without widening `:9090` device RPCs.
3. **Live Voice HUD Telemetry:** `duq-voice` knows exact turn phases (`listening`, `thinking`, `speaking`, `idle`), barge-in cancellations, and live user/assistant transcripts, but does not stream them back to the node.
4. **Cross-Platform Ambient Duck HUD & System Tray:** A single `duq-node` binary should render an unobtrusive, non-focus-stealing, transparent floating Duck pill + system tray icon on both Linux (`X11`/GTK3+WebKit2GTK+AppIndicator via `dlopen`) and Windows (Win32+`WebView2`+`Shell_NotifyIconW`), with Push-to-Talk, mute, live waveform/subtitles, and compact unified dialog history, falling back cleanly to headless mode when no GUI display exists.

## What Changes

- **Node Identity & Agent Context:**
  - Add migration `0018_nodes_identity.sql` adding immutable `id uuid` and `description text` to `nodes` and `node_invites`.
  - Add `NewID`/`ParseID` and `SetMeta` in `internal/nodes`; persist and expose `id` and `description` in `internal/nodes/postgres`, `internal/nodes/manager`, `nodes_list`/`nodes_invite`/`nodes_rename` tools, `ClientService` (`client.proto`), and Mini App (`web/`).
  - Enrich `[channel: node/<device> (...), modality: voice]` turn metadata in `internal/agent` via `Parts.NodeLabel` so Duq sees the node's title and description.
  - Resolve nodes by either `name` or `id` (UUID) in `nodes/manager` and pass `DUQ_CLIENT_ORIGIN` and `DUQ_NODE_ID` into node `.env` on install/claim.
- **`ClientService` Node Authentication:**
  - Extend `launchValidator` in `cmd/duq` to accept `Authorization: node <id-or-name>:<DUQ_NODE_KEY>` verified in constant time against `secrets.Node(name)`, alongside `tma <initData>`.
- **Live Voice HUD Telemetry:**
  - Add `HudPhase` and `HudState` to `proto/duq/voice/v1/voice.proto` (`AudioDown.hud`, `BrainCommand.status_text`).
  - Emit `HudState` updates on speech onset, transcription/thinking, clause TTS synthesis, playback completion, barge-in (`CONTROL_CLEAR`), and `CONTROL_STOP_MIC` in `voice/src/duq_voice/`.
  - Add PCM RMS mic-level metering, `SetMuted`/`ToggleMute`, `TriggerListen` (Push-to-Talk), `StopListen`, and `OnHud` callbacks in `internal/node`.
- **Cross-Platform Ambient Duck HUD & System Tray (`internal/node/hud`):**
  - Add loopback token-authenticated HTTP+SSE server + `ClientService.ListActivity` history proxy + embedded Precision Industrial Dark animated vector Duck UI.
  - Add Linux (`dlopen` GTK3 + WebKit2GTK + Ayatana AppIndicator, headless fallback) and Windows (pure-Go Win32 `Shell_NotifyIconW` + layered non-activating `WebView2` overlay with `WDA_EXCLUDEFROMCAPTURE`) desktop drivers.
  - Wire HUD and voice controller in `cmd/duq-node`, and add `voice_stub.go` (`!linux || !cgo`) so `duq-node` cross-compiles cleanly for Windows (`GOOS=windows GOARCH=amd64 CGO_ENABLED=0`).
