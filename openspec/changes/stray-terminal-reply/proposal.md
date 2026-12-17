## Why

On the production installation, a second run of the install command over an existing configuration, on GNOME Terminal
over `ssh -t`, showed `^[[?61;1;21;22c` twice in front of the Claude CLI's sign-in screen, and the text became the start
of the CLI's input line. It is a terminal's reply to Primary Device Attributes (`ESC [ c`) that came after the program
that asked for it had returned.

The step `Database and bus` is a program of the styled dialogue's library (`charm.land/bubbletea/v2`, our fork
`github.com/duq-ecosystem/bubbletea/v2`). It queries the terminal when it starts (synchronized output, Unicode core,
the keyboard enhancements) and, when it ends within a second of a query, sends `ESC [ c` and reads the replies for at
most 500 ms. Over a link whose round trip is longer, the reply comes after that, and the next reader of the terminal,
`docker compose run` of the sign-in, reads it and passes it into the container's terminal, where the CLI shows it.
Reproduced locally with the real image, the real `docker compose run`, the real CLI and tmux, with a layer that delays
what the terminal sends: no stray text at 0, 300 and 400 ms, the stray text at 520 and 700 ms.

## What Changes

- **A line with the duck sends the terminal no query.** A step of the installer, the wait of the pairing and the check
  of a sign-in's answer, which show the duck and have no input field, run their program without input: the library
  then sends no query, at their start or at their end, and reads nothing of the terminal. No reply of the terminal can
  come after they returned, whatever the round trip of the link; no timer is involved.
- **Ctrl-C there is the terminal's SIGINT.** Without input the terminal stays in its line discipline, so Ctrl-C there
  is the SIGINT the terminal sends, which `duq install`, `duq pair` and `duq login` already catch: it cancels their
  context, stops the command of the line, and ends them with 130 and `duq: interrupted`. The library's own signal
  handler is off, so that the SIGINT has that one path.
- Tests: a unit test that a step, a wait and a check send none of the queries; the unit tests of an interrupted step
  and wait cancel the context, as the SIGINT does; a pipeline test presses Ctrl-C at `Database and bus` of the real
  installer on its controlling terminal.

## What is stored

Nothing. No table, column, variable or file of an installation changes.

## What is deliberately absent

- A change of the fork of the library and of `go.mod`: `tea.WithInput(nil)` already sends no query and reads no reply,
  in the fork and in the upstream `charm.land/bubbletea/v2` v2.4.1.
- A change of the questions (the menu and the input fields): they read the terminal while the owner answers, and read
  their replies then.
- A change of `internal/version/VERSION`.

## Capabilities

### Modified Capabilities

- `install`: a line with the duck sends the terminal no query; Ctrl-C there ends the installer as its SIGINT.

## Impact

- `internal/install/screen/styled.go`: the program of a line with the duck.
- `cmd/duq/pair.go`: the wait can no longer return the interruption of a question.
- `internal/install/screen/styled_test.go`, `test/compose/install_test.go`.
- `docs/capabilities.md`: the row of `stray-terminal-reply`.
