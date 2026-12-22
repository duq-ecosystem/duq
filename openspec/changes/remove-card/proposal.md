## Why

On the production installation the approval card of `connectors_remove` shows the tool's description, which is
written for the model: `Remove a connected server with its tools and its key. The owner confirms it first. Every
tool of a connected server asks … /key <connector> <key> …`. The cards of `connectors_connect` and
`connectors_set_tools` show a line of the call. The gate describes a pending call by the tool's card and, for a
tool without one, by its description (`approval.requestApproval`); `connectors_remove` is the one tool of the
manager with consequences and no card, and no requirement says what its card shows.

## What Changes

- `connectors_remove` has a card: `Remove <title> — <address>` of the kept connector, and the refusal
  `No MCP server is connected as <name>.` for a name that is not kept, before the owner is asked.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `connector-hardening`: a new requirement, what the card of `connectors_remove` shows.

## Impact

Code: `internal/connectors/manager/provider.go` (`removeCard`). Stored: nothing. Dependencies: none.

Deliberately absent: the gate's use of a tool's description for a tool without a card is unchanged; it is what a
server's tool without a card of its own would show, and every tool of Duq with consequences now has one.
