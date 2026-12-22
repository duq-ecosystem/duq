## Why

A review of the structure and the size of the application, the ports and their doubles found no dead code and no
unused name, and a short list of what the code holds beyond what it needs: forwarders with one caller, a second map
and a second type kept beside the first, a contract suite that writes one loop four times, and a refusal in a double
that only the double's own test reaches. The owner's order is that the code becomes smaller with its behaviour as the
specs state it.

## What Changes

- `internal/agent`: `intake.receive`, a forwarder with one caller, is the callback `Run` gives the channel;
  `sendReply`, which `intake.reply` wrapped only to log, is part of `intake.reply`.
- `internal/discovery`: the record of a found tool carries its score; the local type `scored` and the loop that
  copied it are gone.
- `internal/version`: `Since` finds the current note in the loop that parses the versions; the map `byVersion` is
  gone.
- `internal/channel/telegram`: `approvalData`, a concatenation, is written at its two uses.
- `internal/provision`: `ErrEmptyCredential`, exported and compared nowhere, is the error where it is returned.
- `internal/nodes/nodestest`: the contract asks both requests by one helper, `all`, and starts the waiting requests
  by one helper, `waiting`.
- `internal/channel/channeltest`: `New` creates the two maps the setters created lazily; `Send` does not refuse a
  part outside the text, and the test of that refusal, the one caller that reached it, is gone. The rule of the port
  is tested on the Telegram adapter (`Pipeline: A part outside the text is an error`).
- `internal/identity/identitytest`: whether there is an owner is whether an account is kept.
- `test/integration/migrations_test.go`: one helper reads a column, in place of three copies.
- The package comment of `internal/install` names the ports that exist.

No behaviour a user observes changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `test-pyramid`: a double holds only what its contract or a test of a consumer reaches.

## Impact

Code: `internal/agent`, `internal/discovery`, `internal/version`, `internal/channel/telegram/approval.go`,
`internal/provision`, `internal/nodes/nodestest`, `internal/channel/channeltest`, `internal/identity/identitytest`,
`test/integration/migrations_test.go`, one comment of `internal/install/install.go`.
Stored: nothing. Dependencies: none.

Deliberately absent:

- `toolstest.Memory.Calls` as `slices.Clone`: it returns nil for no call where the tests compare with an empty list.
- The view `channeltest.Pairing` as one embedded interface: the port `channel.Pairing` has a method `Paired`, the
  name the field would take.
- `postgres.Sealer.Open`, whose two errors share a format: one more branch would not make it shorter.
- `approval.Recorder`, the function of identifiers and the ports of the node: each is named by a requirement and
  goes in a change of its own.
