## Why

A fresh-context hygiene audit across the channels, group/topic sessions, skills, triggers, and connectors packages surfaced residual dead code, duplicate test contract runs, duplicate argument-checking helpers, unused port methods (`connectors.Resources.Unsubscribe`), test-only production structs (`manager.Featured`), and stale session/talker leftovers (`"task:"` session prefix, `talkerTurn` staging, write-only `groupMeta.adminKnown`). Removing every unused symbol and duplicate check keeps the codebase minimal (`A-2`), avoids running identical contract scenarios twice in CI (`AGENTS.md`), and aligns comments and architecture docs with the live implementation.

## What Changes

- **Channel contract & `"say:"` choice prefix (`internal/channel`, `internal/channel/channeltest`, `internal/channel/telegram`)**: Export `channel.SayChoicePrefix = "say:"`, remove duplicate `channeltest.RichContract` (already covered by `channeltest.Contract`), remove write-only `groupMeta.adminKnown` and single-caller `telegram.Channel.command`, deduplicate `userDisplayName` over `formatUserName`, and refresh pre-topic address doc comments.
- **Tool schema & skills double (`internal/toolschema`, `internal/skills/tools`, `internal/triggers/runner`, `internal/skills/skillstest`)**: Consolidate duplicate `decodeChecked` helpers into `toolschema.Decode` and remove unused `skillstest.NewWithClock`.
- **Agent fold & session hygiene (`internal/agent`)**: Remove unproduced `"task:"` prefix from `isOwnerSession`, drop unused boolean return from `ledger.approvalOrigin`, simplify `talkerTurns` by removing dead `talkerTurn` fields and `turn.talkerMsgs` trigger staging in `"main"`, and update `send_file` description for shared chats.
- **Connectors port & curated catalog (`internal/connectors`, `internal/connectors/mcp`, `internal/connectors/a2a`, `internal/connectors/manager`)**: Remove unused `connectors.Resources.Unsubscribe` port method (`A-2`) and redundant test-only `manager.Featured` wrapper struct in favor of `Dependencies.Catalog`.
- **Mini App & docs (`web/src/App.tsx`, `AGENTS.md`, `docs/architecture.md`)**: Remove dead `#/settings` and `#/system` hash aliases and duplicate `formatActivityInput` JSON parser in `web/src/App.tsx`, and update package/port tables in `AGENTS.md` and `docs/architecture.md`.

## Capabilities

### New Capabilities

_(none)_

### Modified Capabilities

- `group-chats`: Remove unproduced `"task:<id>"` prefix from the session list in `Independent multi-session threads in the journal fold`.
- `external-connectors`: Align `The manager is built of its ports and the shipped list` with `Dependencies.Catalog` after retiring unused `manager.Featured`.

## Impact

- `internal/channel`, `internal/channel/channeltest`, `internal/channel/telegram`
- `internal/toolschema`, `internal/skills/skillstest`, `internal/skills/tools`, `internal/triggers/runner`
- `internal/agent`
- `internal/connectors`, `internal/connectors/mcp`, `internal/connectors/a2a`, `internal/connectors/manager`, `internal/client`
- `web/src/App.tsx`, `AGENTS.md`, `docs/architecture.md`
