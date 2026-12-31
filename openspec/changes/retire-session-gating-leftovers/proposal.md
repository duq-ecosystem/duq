## Why

Two remnants of the old session-based tool quarantine still exist in `internal/agent`:
1. `configure_this_chat` (`chats.go`) and `extraToolProvider` (`turns.go`) were added when owner turns inside `group:*` lacked `Gate` (and therefore lacked `manage_chats`). With user-based gating (`isOwnerTurn`), owner turns everywhere already expose `Gate` (including `manage_chats`), so group owner turns currently receive two overlapping chat-policy tools (`manage_chats` and `configure_this_chat`) and dynamically mutate the tool list per turn (breaking static prompt-cache tool uniformity `A-25`).
2. `writeSource` in `context.go` still gates `[..., reply_modes: text,voice]` on `t.isOwnerSession()` rather than `t.isOwnerTurn()`, hiding voice reply mode metadata on owner voice messages inside group rooms even though `set_reply` is exposed by `isOwnerTurn()`, and `Parts.ChatTools` in `agent.go` still carries an outdated doc comment mentioning non-main sessions.

## What Changes

- **Unify Room Configuration into `manage_chats` and Remove `configure_this_chat` + `extraToolProvider`**: Allow `manage_chats` (`action: "configure"`) to default `channel`, `address`, `parent_address`, and initial `title` from the active group/topic `turnPlace` when omitted inside a `group:*` turn (while refusing blocked chats/parents and still requiring explicit `channel` and `address` outside group rooms), and remove `configure_this_chat`, `extraToolProvider`, and `ownerTurnTools` so `turnTools` returns the exact static `Gate` tool list on every owner turn (`A-25`).
- **Align `writeSource` Voice `reply_modes` and `Parts.ChatTools` Comment with `isOwnerTurn()`**: Gate `reply_modes: text,voice` on `t.isOwnerTurn()` in `internal/agent/context.go`, update `internal/persona/agent.md` (`Save owner room rules via manage_chats`), and update the `Parts.ChatTools` doc comment in `internal/agent/agent.go`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `group-chats`: Replace duplicate `configure_this_chat` + `extraToolProvider` with `manage_chats` active-room defaulting on owner group turns, and align voice `reply_modes` metadata with `isOwnerTurn()`.

## Impact

- `internal/agent/chats.go`, `internal/agent/turns.go`, `internal/agent/context.go`, `internal/agent/agent.go`
- `internal/persona/agent.md`, `internal/persona/persona_test.go`
- `internal/agent/group_test.go`, `internal/agent/skills_contour_test.go`, `internal/agent/trigger_test.go`, `internal/agent/turns_test.go`
