## Why

The arguments of a tool call are checked against the tool's schema in two ways: the discovery checks a found tool
with `jsonschema-go`, and the provider of the connectors checks its managing tools with a function of its own that
reads `properties` and `required` by hand and panics on a schema it cannot read. One duty, two implementations.

## What Changes

- One function checks the arguments of a call against a schema; the discovery and the connectors' provider call it.
- The schemas of the managing tools say what the hand check enforced: no other argument, and a required text that
  is not empty.
- The text the model reads of a refused call of a managing tool becomes the one the discovery gives.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: the arguments of a tool are checked by one function.
- `external-connectors`: the text of a call with wrong arguments begins with the tool's name and a colon.

## Impact

Code: `internal/toolschema` (new), `internal/discovery`, `internal/connectors/manager`, `.golangci.yaml`,
`docs/architecture.md`, `AGENTS.md`. Stored: nothing. Dependencies: none new (`jsonschema-go` is used already).
