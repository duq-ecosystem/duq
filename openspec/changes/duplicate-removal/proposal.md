## Why

A reading of the whole working code found the same logic written in several places and types that repeat each other's
fields: the model's message of a step is assembled in three engine adapters, the fields of an approval are copied
through four types, a command's failure is named by a function and by a type, the install directory is found twice.
Each copy is a second reason to change (the single responsibility of SOLID) and a place where two copies drift.

## What Changes

Every item removes a copy and changes no behaviour, text, variable, table or dependency.

- The engines: one function builds the model's message of a step; the transcript is written by one loop; the remote
  engine loses the checks and the copy that guard nothing; the native adapter's delta of a tool call embeds the tool
  call; the question "does this message hold a tool part" has one place.
- The agent and the connectors: an approval's fields are declared once, in `approval.Pending`; `agent.Limits` embeds
  `discovery.Limits`; a declared header is one type; a shipped server embeds `Connector`; the tools of a server are
  read by one function; `hostName` leaves.
- The programs: a command's failure is named by `runCommand` alone; the install directory and the home directory are
  each found by one function; the three `--status` endings are one; the wrapper `parse` of `cmd/duq`
  leaves; a file Duq replaces is written by `atomicfile.Write`; a variable that must be above zero is marked on
  its field.
- Telegram: `Username` and `ErrTokenRefused`, used by the token check alone, join it.

Stored: nothing new. The JSON of the journal's events, of the column `headers` and of `featured.json` keeps its keys.

Deliberately absent:

- Nothing an owner observes, and no requirement of `openspec/specs/`, changes: an item that would change either is
  left as it is and reported.
- No new package, interface or dependency.
- The checks that fail fast (`agent.New`, the gate) stay.
- The digest of the offered tools of Antigravity, the session identifier of Claude and the empty schema of a tool stay:
  each is named by a design or a port.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: gains the requirement that the model's message of a step and the fields of an approval have one
  source.

## Impact

`internal/engine` and its adapters, `internal/dialog`, `internal/agent`, `internal/approval`, `internal/connectors`,
`internal/connectors/registry`, `internal/install`, `cmd/duq`, `cmd/duq-node`, `internal/channel/telegram`, their
tests, `AGENTS.md`.
