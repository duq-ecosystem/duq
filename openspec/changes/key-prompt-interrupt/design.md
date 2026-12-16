## Context

`native.Login` asks `API key of the model provider:` through `lineReader`. On a terminal, `lineReader` puts the
terminal in raw mode (`term.MakeRaw`) and reads with `term.Terminal.ReadLine` in bracketed paste mode. Raw mode clears
`ISIG`: the terminal sends no `SIGINT` on Ctrl-C, so the context of `untilInterrupted` in `cmd/duq` is never
cancelled, and the byte `0x03` reaches `Terminal`. `Terminal.readLine` returns `io.EOF` for `0x03` outside a paste and
for Ctrl-D on an empty line alike, and `lineReader` maps `io.EOF` to `errNoKey`.

## Decisions

### D-1. The keyboard reader

`lineReader` gives `Terminal` the terminal's input through `keyboard`, an `io.Reader` that returns the bytes before
the first `0x03` of a read together with `engine.ErrInterrupted`. `Terminal` handles those bytes, then returns the
read error from `ReadLine`; `lineReader` returns it as it returns any error other than `io.EOF` and
`term.ErrPasteIndicator`, after restoring the terminal's state. Ctrl-D on an empty line stays `errNoKey`. Without a
terminal nothing changes: there Ctrl-C is `SIGINT`.

### D-2. The port's error

`internal/engine` declares `ErrInterrupted` (text `interrupted`) beside the other errors every adapter returns the same
way. The Claude and Antigravity sign-ins run their CLI, which handles its own Ctrl-C, and do not return it.

### D-3. The command

`cmd/duq` `Login` maps `engine.ErrInterrupted` to `errInterrupted` (exit status 130, `duq: interrupted`), as `install`
maps `screen.ErrInterrupted`. The installer runs `duq login` as a dialogue in the core's container and already ends as
an interruption when a dialogue ends with 130.

### D-4. The calls of `getMe`

The calls of `getMe` in one run of the install command:

- The installer process: one per bot token answered at `Telegram bot token`, in `telegram.Username`
  (`internal/install/ask.go`), which checks the answer; a refused token is asked again and the new answer is checked
  once. No call when the token is kept from an existing `.env` or given by the environment.
- The `duq pair` container, only when no owner is paired and the existing `.env` names no owner identifier: one, in
  `Channel.Link`, for the bot's username in the start link. `duq pair --status`, `duq pair --external-id` and
  `duq login` make none.
- The core, started by `docker compose up -d --wait`: one at its start, in `Channel.CheckToken`.

No process asks twice for one token, so no call is removed. The bot's name is not passed from the installer to the
`duq pair` container: that would be a mechanism between two processes. A failed call already ends the process at
once: `telegram.Username` returns the error of the call, which names `getMe` and the address of the Bot API.

## Risks / Trade-offs

- A `0x03` inside a bracketed paste also interrupts. A key holds no control characters.
