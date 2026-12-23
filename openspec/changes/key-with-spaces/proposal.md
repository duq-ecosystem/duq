## Why

A server's key that holds a space cannot be given. A channel hands a command over as its words, and `keepKey` of
`internal/connectors/manager/command.go` took a call of exactly two words, `<name> <key>`, for the only form with a
key: `/key srv Bearer abc` was three words, so it was answered with the usage of `/key` and nothing was kept. A
header whose whole value is the owner's key — a declared header without a value — is where such a key is given:
`Authorization` of a server that wants `Bearer <token>`, or a pair `user password`.

The origin is one rule in one place: the key was read as one word, while the usage Duq tells the owner,
`/key <name> <key>`, names the key as what follows the name.

## What Changes

- The key of `/key <name> <key>` is every word after the name, the words joined by one space each. `keepKey` keeps it
  as it kept the one word; what the journal is given, and what the run of the command does with it, is unchanged.
- `/key` without a key — no word, or the name alone — is the form `/key` does not know, as before. A call of more
  than two words is no longer one.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `external-connectors`: what the key of `/key` is, and which forms of `/key` get the usage.

## Requirements of open changes this change builds on

| Capability | Requirement | Latest text in |
|---|---|---|
| `external-connectors` | `The same actions are commands of the core, kept as inputs` | `tools-live-in-memory` (MODIFIED) |
| `external-connectors` | `The key is kept past the model` | `commands-are-inputs` (MODIFIED) |

## What is stored

Nothing new. The key is kept where it was: the value of the waiting header in the secret `connector/<identity>` of
the store of secrets. No table, no column, no variable.

## What is deliberately absent

- The white space of the key as it was typed. A channel gives a command its words (`channel.Message.Words`), not
  its text: a run of spaces, a tab or a line break between two words of the key is kept as one space. A key that
  differs from another only by that cannot be given by `/key`; the port of the commands is not changed for it here.
- A quoting of the key, or an escape: the key is the rest of the call.
- A check of the key's form: the server answers for it, as before.

## Impact

Code: `internal/connectors/manager/command.go` (`keepKey`). Tests: `internal/connectors/manager/command_test.go`.
Documents: none. Configuration: none. Dependencies: none. Migrations: none.
