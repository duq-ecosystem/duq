# Change: Real-Time WebSocket HUD Stream & Airy Translucent Chat UI (`hud-chat-ui`)

## Why
1. The desktop HUD and system tray originally shipped with Russian labels, raw `ListActivity` audit cards (`SIGNAL · SILENT`), opaque heavy slabs, a manual refresh button, and non-draggable X11 placement.
2. Users need real-time conversation updates pushed over WebSocket without manual refresh buttons, plus an airy translucent smoked-glass shell and semi-transparent chat bubbles.

## What Changes
- **Real-Time Core Stream (`proto/duq/client/v1/client.proto`, `internal/client`, `cmd/duq`):**
  - Add `conversation_only`, `channel`, and `modality` on `ListActivity`, plus server-streaming `WatchActivity(ListActivityRequest) returns (stream ListActivityResponse)` driven by an O(1) `activitySignal` wired to `journal.Append`.
- **Loopback WebSocket & Airy Glass HUD (`internal/node/host`, `internal/node/voice`, `web/src/NodesScreens.tsx`, `internal/nodes/manager/tools.go`):**
  - Add pure-stdlib RFC 6455 `/<token>/ws` on `HudServer` streaming live voice `state` + upstream `WatchActivity` `history` and receiving `action` / `drag_start` / `drag_move` frames.
  - Remove the manual refresh button and sub-header divider bar, restyle the widget into an airy translucent smoked-glass overlay with semi-transparent chat bubbles, English controls, draggable X11/Windows positioning, and monochrome GNOME tray iconography.
