## Why

After shifting tool gating from session scope to user scope (`owner-user-tool-scope`), two minor cleanup items remain:
1. In `internal/agent/rich.go`, `chat_action` gates `delete` and cross-chat `address` to owner-initiated turns (`isOwnerTurn`), whereas `edit`, `pin`, and `unpin` still execute on non-owner turns — allowing a non-owner participant in a group where Duq is an admin to persuade Duq to overwrite Duq's own published messages or pin/unpin group messages.
2. In `internal/skills/tools`, the exported `ReadOnlyTools` constructor became unused outside its own unit test once `ExternalGate` was removed.

## What Changes

- **Owner-Only `edit`, `pin`, `unpin`, and `delete` in `chat_action`**: Rename `richTarget.canDelete` to `richTarget.isOwner` in `internal/agent/rich.go` and reject `edit`, `pin`, `unpin`, and `delete` on non-owner turns (`!target.isOwner`), leaving non-owner turns with strictly non-destructive local actions (`react`, `reply`, `poll`, `chat_action`, `sticker_set`, `sticker`, `animation`).
- **Remove Unused `skillstools.ReadOnlyTools`**: Remove `ReadOnlyTools` from `internal/skills/tools/tools.go` (and update `tools_test.go` and `AGENTS.md`), keeping `Tools(store)` as the single constructor for the four static skill tools.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `rich-replies`: Gate `edit`, `pin`, `unpin`, and `delete` in `chat_action` to owner-initiated turns (`isOwnerTurn`).
- `group-chats`: Reject `edit`, `pin`, `unpin`, and `delete` on non-owner turns in `chat_action`.
- `skills`: Remove retired `skillstools.ReadOnlyTools` helper from `internal/skills/tools`.

## Impact

- `internal/agent/rich.go`, `internal/agent/rich_test.go`, `internal/agent/group_test.go`
- `internal/skills/tools/tools.go`, `internal/skills/tools/tools_test.go`
- `AGENTS.md`
