## Why

On the production installation, Ctrl-C while the install command runs a dialogue in the core's container (the wait of
`duq pair`, or the key question of `duq login` with the engine `native`) shows `duq: interrupted` twice. The command
in the container prints it and ends with 130; the installer sees the exit status 130 of the dialogue, ends as an
interruption and prints it once more. At the key question the first line also lands on the line of the question:
`API key of the model provider: duq: interrupted`. The requirements already state the single line `duq: interrupted`.

## What Changes

- The installer prints nothing of its own when a dialogue in the core's container ends with the exit status 130: the
  command in the container has printed `duq: interrupted` on the installer's terminal. It still ends with 130.
- Ctrl-C at `API key of the model provider:` on a terminal ends the question's line, as Enter does, so what is printed
  next starts on a line of its own.
- `duq pair` on a terminal: the line printed after Ctrl-C in the wait is on a line of its own (already so; now stated
  and tested).

## Capabilities

### New Capabilities

None. The change is a defect fix of requirements other changes add.

### Modified Capabilities

- `install`: a dialogue that ends with 130 ends the installer with 130 and no line of the installer's own.
- `engine-native`: Ctrl-C at the key question ends the question's line.
- `owner-identity`: `duq: interrupted` after Ctrl-C in the pairing is on a line of its own.

## Impact

- `internal/install`: `dialogue` returns `ErrDialogueInterrupted` for the exit status 130.
- `cmd/duq`: `install` maps `install.ErrDialogueInterrupted` to the exit status 130 without a line.
- `internal/engine/native`: the key question writes the line end after Ctrl-C.
- A test of the installer in `test/compose`, with the built image, and unit tests on a pseudo-terminal.
- Nothing is stored. No table, timer, retry, limit, cache, flag, filter or new dependency.
- Deliberately absent: a filter of the dialogue's output; a flag or variable that tells the command in the container
  it runs under the installer; any change of an interruption without a terminal.
- Archive order: the deltas modify requirements that the un-archived changes add: on `install`,
  `A dialogue in the container has the installer's terminal` of `installer-ui`; on `engine-native`,
  `Ctrl-C at the key question interrupts the sign-in` of `key-prompt-interrupt`; on `owner-identity`,
  `An interrupt ends the pairing` of `owner-identity` as `installer-ui` modifies it. This change is archived after
  `key-prompt-interrupt`, `owner-identity` and `installer-ui`.
