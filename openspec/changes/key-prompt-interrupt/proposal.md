## Why

On a terminal, Ctrl-C at the native engine's question `API key of the model provider:` ends `duq login` with
`duq: no API key was entered` and the exit status 1, so the installer reports a failed sign-in instead of an
interruption. Every other question of the installer ends with `duq: interrupted` and the exit status 130.

The question reads the line with `golang.org/x/term`'s `Terminal` in raw mode. Raw mode turns the terminal's signals
off, so Ctrl-C arrives as the byte `0x03` instead of `SIGINT`, and `Terminal.ReadLine` reports that byte as `io.EOF`,
exactly as it reports Ctrl-D on an empty line. The adapter maps `io.EOF` to "no API key was entered".

The project owner also saw one run of the installer on the production server fail with
`telego: getMe ... connection reset by peer` and asked that one run validate the bot token with exactly one `getMe`
per process. Every `getMe` of a run was listed (see `design.md`): no process makes more than one for one token, so
that part changes no code.

## What Changes

- Ctrl-C at `API key of the model provider:` on a terminal ends the sign-in with `engine.ErrInterrupted`, the
  terminal restored; `duq login` ends with the single line `duq: interrupted` on standard error and the exit status
  130, and the installer, which runs `duq login` as a dialogue, ends as an interruption.
- The engine port names `ErrInterrupted`, the error of a sign-in in which the owner pressed Ctrl-C.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `engine-native`: Ctrl-C at the key question interrupts the sign-in.

## Impact

- `internal/engine`: `ErrInterrupted`.
- `internal/engine/native`: the key question's terminal input ends at Ctrl-C with `engine.ErrInterrupted`.
- `cmd/duq`: `login` maps `engine.ErrInterrupted` to `duq: interrupted` and 130.
- Nothing is stored. No table, timer, retry, limit, cache or new dependency.
- Deliberately absent: any change of the `getMe` calls; a way to pass the bot's name between the installer and the
  `duq pair` container; a retry of a failed `getMe`.
- Archive order: none. The delta adds a requirement to `openspec/specs/engine-native/spec.md`, which exists. The
  installer's handling of a sign-in that ends with 130 is the requirement
  `A dialogue in the container has the installer's terminal` of the un-archived change `installer-ui`; this change
  relies on it and does not modify it.
