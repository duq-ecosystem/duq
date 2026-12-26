# Change: Precision Industrial English HUD, Tray, and Unified Chat (`hud-chat-ui`)

## Why
1. The desktop HUD and system tray shipped with hardcoded Russian labels, tooltips, and tray menus, and three Russian placeholders remained in `web/src/NodesScreens.tsx` and `internal/nodes/manager/tools.go`, violating open-source English defaults.
2. Expanding `"Duq HUD"` displayed raw `ClientService.ListActivity` audit cards (`SIGNAL · SILENT` background feed polls, reverse-chronological order, 200-rune truncation, raw backticks) instead of a real chronological conversation chat.
3. Visual polish suffered from a clipped outer `box-shadow` rectangle on X11 RGBA windows, downward expansion past the bottom edge of 1080p screens, Unicode/color-emoji buttons, and a flat cartoon tray/avatar icon.

## What Changes
- **Protobuf & Core (`proto/duq/client/v1/client.proto`, `internal/agent`, `internal/client`, `cmd/duq`):**
  - Add `bool conversation_only = 2` to `ListActivityRequest` and `string channel = 8`, `string modality = 9` to `ActivityItem`.
  - Populate `TurnSummary.Channel`, `TurnSummary.Node`, `TurnSummary.Modality` with a `1200`-rune client summary limit (`clientSummaryCut`) while keeping `summaryCut = 200` for the LLM `journal` tool.
  - Paginate and filter `clientStatus.Activity` when `conversationOnly` is true to exclude silent background signals and `joined` turns, resolve `node/<name>` to the node's display title, and clear raw signal payloads on delivered proactive turns.
- **Native Desktop & Mini App English Chrome (`internal/node/voice/desktop_linux.go`, `internal/node/host/hud_windows.go`, `web/src/NodesScreens.tsx`, `internal/nodes/manager/tools.go`):**
  - Convert all HUD, tray menu, tooltip, and placeholder strings to idiomatic English.
  - Anchor `"Duq HUD"` bottom-right (`380x58` compact, `380x460` expanded upward above taskbar/dock), support pointer dragging (`drag_start`/`drag_move`) across the desktop, and replace tray SVGs with native-style monochrome white geometric Duck glyphs with status dots.
- **HUD Chat UI (`internal/node/host/ui/*`, `internal/node/host/hud*.go`):**
  - Send `conversationOnly: true` from `/history`, clear stale `UserText`/`AgentText` on `idle`, and render chronological left/right chat bubbles, attachment chips, safe inline/fenced code formatting, live streaming voice turns, monochrome SVG action icons, and zero outer clipped drop-shadow.
