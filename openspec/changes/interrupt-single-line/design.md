## Context

`cmd/duq` `main` prints `duq: <error>` on standard error for every error but `errStatus`, and `errInterrupted` is the
error `interrupted` with the exit status 130. `duq pair` and `duq login` return it when the owner presses Ctrl-C in
their dialogue. The installer runs them in the core's container with `docker compose run` on its own terminal
(`internal/install` `dialogue`); the container's standard output and standard error are that terminal. `dialogue`
maps the exit status 130 to `screen.ErrInterrupted`, which `cmd/duq` `Install` maps to `errInterrupted`: `main` prints
`duq: interrupted` a second time.

`native.Login` reads the key with `golang.org/x/term`'s `Terminal` in raw mode. Enter makes `Terminal` write `\r\n`;
Ctrl-C ends the read (`keyboard`, D-1 of `key-prompt-interrupt`) with nothing written, so the cursor stays after the
question and the typed text, and `main` prints `duq: interrupted` there.

The styled wait of `duq pair` (`screen.styled.Wait`) draws an empty view when Ctrl-C ends it: the cursor is at the
start of the duck's line, and the next line is on a line of its own.

## Decisions

### D-1. Who prints the line

The command that was interrupted prints `duq: interrupted`: it must when it runs alone, and it cannot tell that it runs
under the installer without a mechanism between the two processes. The installer therefore prints nothing for a
dialogue that ended with 130. `internal/install` declares `ErrDialogueInterrupted`, which `dialogue` returns for the
exit status 130 instead of `screen.ErrInterrupted`. `cmd/duq` declares `errInterruptedShown`, a `codedError` with the
exit status 130, which `main` does not print, as it does not print `errStatus`; `Install` maps
`install.ErrDialogueInterrupted` to it. Ctrl-C in a question or a step of the installer's own screen stays
`screen.ErrInterrupted` and `duq: interrupted`.

### D-2. The key question ends its line

When `Terminal.ReadLine` returns `engine.ErrInterrupted`, `lineReader` writes `\r\n` to the terminal before it
restores the terminal's state, as `Terminal` does for Enter; raw mode does not turn `\n` into `\r\n`. Ctrl-D and other
errors write nothing.

## Testing

- `internal/engine/native`: on a pseudo-terminal, `sk-` and Ctrl-C at the key question: what is written next follows
  `sk-\r\n`.
- `internal/install/screen`: on a pseudo-terminal, a line written after Ctrl-C in the styled wait is a row of its own.
- `test/compose`: the program `duq` taken out of the built image, as `install.sh` takes it, runs `duq install` on a
  pseudo-terminal with an existing `.env` that names the engine `native`, the image, free ports and
  `DUQ_TELEGRAM_OWNER_ID=42`, so that the owner is paired without Telegram and no model provider is asked. At
  `API key of the model provider:` Ctrl-C is typed: the installer ends with 130, and the screen, read with
  `github.com/vito/midterm`, shows `duq: interrupted` once, as a row of its own. The stack is removed with
  `docker compose down -v`.
- The pairing wait through the install command needs the real Telegram: it is verified on the production
  installation.

## Risks / Trade-offs

- A command in the container that ends with 130 without printing `duq: interrupted` would end the installer without a
  line. Every dialogue the installer runs is `duq pair` or `duq login`, which print it.
