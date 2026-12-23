## Why

The connectors' manager answered `No MCP server is connected as <name>.` from seven places: `on`, for an action that
found its connector gone, and six actions that each asked first whether the store kept the name (`SetTools`,
`Remove`, the command `key`, the cards of `connectors_set_tools` and of `connectors_remove`, a call that begins a
sign-in). `on` gave its action the connector and a flag `found`, and every action but one opened with the same
branch on the flag. One rule was written seven times, and an action added later could forget it.

## What Changes

A refactoring: every text the owner and the model are given is the same, and no requirement is added.

- `unlessGone` is the one place that turns `connectors.ErrNotFound` into the answer that the server is not
  connected. The function `notConnected` goes.
- `on` gives its action a kept connector only, and answers by `unlessGone` both a name the store does not keep and
  an action that found its connector gone. The flag `found` and the six branches on it go.
- `connect`, the one action that goes on without a kept connector, reads the store itself and answers by
  `unlessGone`.
- The command `key` tells that the connector its key was kept for is no longer the one under the name by returning
  `connectors.ErrNotFound`, as the store does.

Checked with it and left as it is, the text Duq cuts. Four places cut a text, and they are four requirements in
force with four different results, not copies of one rule:

- the card of a server's tool: the first line of the description, past 200 characters cut between words and
  followed by `…` (`connector-hardening`, `A card shows what will happen, in Duq's words`);
- the result of a call: cut at `DUQ_CONNECTORS_RESULT_LIMIT` bytes, at a whole character, followed by
  `… (cut: the result was <n> bytes)` (`connector-hardening`, `What a server sends is bounded`);
- a record of `tool_search`: the first 500 characters of the description, with no mark (`tool-discovery`,
  `The model finds a server's tools by a search`);
- a framed text: their words cut inside the quotes so that every frame stays closed, followed by
  `… (cut: the text was <n> bytes)` (`connector-sign-in`).

One function for the four would change the unit (characters or bytes), the place of the cut or the mark of three of
them, which the owner and the model read: a decision of the owner, not a refactoring.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None.

## Impact

Code: `internal/connectors/manager` (`manager.go`: `on`, `unlessGone`, `connect`, `SetTools`, `Remove`;
`command.go`: the command `key`; `provider.go`: the cards of `connectors_set_tools` and `connectors_remove`, `call`;
`text.go`: `notConnected` goes). The sign-in (`signin.go`) is not touched.

Stored: nothing changes. No table, no secret, no variable. Dependencies: none.

Deliberately absent:

- No change of any text, of the order of the checks of an action, or of what an action does for a connector that is
  kept.
- No new test: the tests of the manager that read the answer for a connector that is not kept or was removed
  meanwhile pass before and after, unchanged.
- No one function for the four cuts of a text, for the reason above.
