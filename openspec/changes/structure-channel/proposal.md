## Why

The specs of the channel group (`formatted-answers`, `channel-choice`, `link-buttons`) state what the owner
observes and nothing of how the code is built: no package, no port, no budget. An implementer is left with
questions, and the code of the group, 779 lines of working code under 930 lines of tests, has no bound. The owner
ordered every spec to state the structure of its code.

## What Changes

- Each of the three specs gains, as requirements: its packages (duty, imports, importers), its ports with every
  method's Go signature, what it stores, its configuration, its libraries and its budget in lines.
- `formatted-answers`: two requirements that describe a layout Duq no longer builds (a mark around code, a
  quotation inside a quotation) are replaced by what the owner observes of code and of a quotation.
- `channel-choice`: the requirement of the pairing's texts loses the scenario that compares a constant with itself
  and the path of an old owner variable.
- `link-buttons`: the requirement of the link says where the QR code is drawn; the scenario of the plain line,
  whose test compared a format with its copy, goes.
- No code and no test is written by this change. What the code must still do to match is listed in `design.md`
  under "Gaps the code must close", one task each.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `formatted-answers`: the structure of the Telegram adapter; code and quotations as Telegram draws them.
- `channel-choice`: the structure of the channel port, of an adapter's declaration and of the registry; the
  pairing's texts without the old owner variable.
- `link-buttons`: the structure of the drawing of a link; the QR code named exactly.

## Impact

Stored: nothing new; the specs name what is kept today, the line `DUQ_DEFAULT_CHANNEL` of `.env` and the secret
`channel/<adapter>`. No table. Dependencies: none added, none removed. Deliberately absent: a check program or a
pipeline step that counts lines, a key, a flag — the budget is read from the two counts a pull request already
states. Code: none in this change; the gaps name `internal/channel/**`, `.golangci.yaml` and the tests of the link in
`internal/install/screen`.
