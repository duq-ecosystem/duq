# Design: node-hud

## 1. Database Schema (`internal/migrations/0018_nodes_identity.sql`)

```sql
ALTER TABLE nodes ADD COLUMN IF NOT EXISTS id uuid NOT NULL DEFAULT gen_random_uuid();
CREATE UNIQUE INDEX IF NOT EXISTS nodes_id_idx ON nodes (id);
ALTER TABLE nodes ADD COLUMN IF NOT EXISTS description text NOT NULL DEFAULT '';

ALTER TABLE node_invites ADD COLUMN IF NOT EXISTS id uuid NOT NULL DEFAULT gen_random_uuid();
ALTER TABLE node_invites ADD COLUMN IF NOT EXISTS description text NOT NULL DEFAULT '';
```

- `nodes.id` is immutable once created (`ON CONFLICT (name) DO UPDATE` never overwrites `nodes.id`).
- Existing rows (such as `laptop`) automatically receive a UUIDv4 on migration without breaking `DUQ_NODE_NAME` or `secrets.Node(name)`.
- `nodes.Store` keeps 5 methods (`interfacebloat: max: 5`): `Upsert`, `SetMeta(ctx, name, id, title, description *string)`, `Touch`, `List`, `Delete`.

## 2. Protobuf Contracts

- `proto/duq/voice/v1/voice.proto`:
  - `enum HudPhase { HUD_PHASE_UNSPECIFIED = 0; HUD_PHASE_IDLE = 1; HUD_PHASE_LISTENING = 2; HUD_PHASE_THINKING = 3; HUD_PHASE_SPEAKING = 4; }`
  - `message HudState { HudPhase phase = 1; string user_text = 2; string assistant_text = 3; string status_text = 4; }`
  - `AudioDown` field `HudState hud = 6;`
  - `BrainCommand` field `string status_text = 5;`
- `proto/duq/client/v1/client.proto`:
  - `NodeStatus`: `string id = 8; string description = 9;`
  - `CreateNodeInviteRequest`: `string description = 3;`
  - `CreateNodeInviteResponse`: `string id = 5; string description = 6;`
  - `RenameNodeRequest`: `optional string description = 3;`
  - All 15 `ClientService` RPCs remain unchanged, preserving 1-to-1 pairing with `client.NodeActions`.

## 3. Dual Authentication on `ClientService` (`cmd/duq/core.go`)

- `launchValidator` accepts:
  - `Authorization: tma <initData>` (existing Telegram Mini App owner check)
  - `Authorization: node <id-or-name>:<key>` (resolves `<id-or-name>` to canonical `nodes.Name`, parses `<key>` via `nodes.ParseKey`, compares `key.Hash()` in constant time against `secrets.Node(name)`).
- Revoking/removing a node deletes `secrets.Node(name)`, immediately invalidating both `:9090` tunnel and `:443` `ClientService` access.

## 4. Loopback HUD Architecture (`internal/node/hud`)

- `internal/node/hud` runs a loopback-only HTTP+SSE server on `127.0.0.1:0` guarded by a per-process random hex token in the URL path (`/<token>/`):
  - `GET /<token>/` (+ `/app.js`, `/styles.css`, `/duck.svg`): embedded Precision Industrial Dark HUD UI (`docs/design-system.md`).
  - `GET /<token>/state`: current `node.HudSnapshot` JSON.
  - `GET /<token>/events`: SSE stream pushing live snapshots (~25 Hz throttled RMS + immediate phase/subtitle/mute/connection changes).
  - `POST /<token>/action`: `{"kind": "push_to_talk" | "stop_listen" | "toggle_mute" | "toggle_expand" | "hide" | "show" | "drag"}`.
  - `GET /<token>/history`: server-side Go proxy calling `POST <DUQ_CLIENT_ORIGIN>/duq.client.v1.ClientService/ListActivity` with `Authorization: node <id-or-name>:<DUQ_NODE_KEY>`. `DUQ_NODE_KEY` never enters WebView JS, and no CORS headers are needed on `ClientService`.
- **Linux Driver (`desktop_linux.go`, `linux && cgo`):**
  - Checks `DISPLAY` / `WAYLAND_DISPLAY` and `DUQ_NODE_HUD != "off"`.
  - Uses `dlopen`/`dlsym` (`libgtk-3.so.0`, `libgdk-3.so.0`, `libwebkit2gtk-4.1.so.0`, `libayatana-appindicator3.so.1`) with zero build-time `-dev` headers. Falls back cleanly to headless mode if libraries or display are absent.
  - Floating window: `decorated=false`, `keep_above=true`, `accept_focus=false`, `focus_on_map=false`, `skip_taskbar_hint=true`, `skip_pager_hint=true`, RGBA visual + transparent WebView background, dynamically resized between compact pill (`360x76`) and expanded history (`360x420`).
- **Windows Driver (`desktop_windows.go`, `windows`):**
  - Pure-Go Win32 `Shell_NotifyIconW` tray icon + context menu (`user32.dll`, `shell32.dll`, `gdi32.dll`) and `WS_EX_TOPMOST | WS_EX_TOOLWINDOW | WS_EX_NOACTIVATE | WS_EX_LAYERED` overlay with `SetWindowDisplayAffinity(..., WDA_EXCLUDEFROMCAPTURE)` hosting `WebView2` (or Edge app-window fallback).
