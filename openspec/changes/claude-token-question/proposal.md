## Why

On the production installation the Claude sign-in failed twice in a row: the Claude CLI printed its token on the
owner's terminal, and `duq login` ended with `the Claude CLI printed no token`. The sign-in read the token off a copy of
the CLI's screen kept in Duq's memory, of the size the owner's terminal had when the sign-in started. Under
`docker compose run` the container's terminal has the size 0 × 0 at the start of its program and gets its real size a
moment later, so that copy was a screen of no rows: each line the CLI printed was drawn over the one before on its
only row, and once the CLI printed the token and the lines after it in one write, the copy never held the token. Duq
therefore neither took the token nor kept it off the owner's terminal. Reading a program's screen is a workaround
that depends on how the program draws and on the terminal's size; the owner ordered it cut out.

## What Changes

- The Claude sign-in runs `claude setup-token` with the owner's terminal as its standard streams, as the Antigravity
  sign-in runs `agy login`: no pseudo-terminal of Duq's, no copy of the CLI's screen, nothing of it read, nothing of
  it hidden. The CLI shows its link, takes its code and prints the token on its own screen, as its documentation
  says it does.
- When the CLI has exited with 0, Duq asks for the token in its own sign-in field, `Token the Claude CLI printed
  above`, as it asks for the native engine's key; the field shows what is pasted, as the key's field does. The token
  is checked as today, by one step of the CLI with it. A token the CLI refuses is shown with `the Claude CLI refused
  the token` and asked again at once; the CLI's sign-in does not run again.
- The engine adapter port separates the runtime's own sign-in, run once on the owner's terminal, from the attempts
  of Duq's question and check, which a refusal repeats.
- Deleted: the reading of the CLI's screen (`untilToken`, `printedToken`, `lastStart`, `holdsOnlyToken`,
  `tokenText`, `tokenRune`, `controlSequences`), the pass-through over a pseudo-terminal with its raw mode and its
  cancellable reader (`onTerminal`, `stopTyping`), their tests, the integration test of a terminal's late reply, and
  the dependencies left unused.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `engine-claude`: the token is asked in Duq's field after the CLI's own sign-in; the reading and hiding of the
  CLI's screen and the hand-back of the owner's terminal are removed.
- `signin-native-screens`: Duq reads nothing off a runtime's own screen.
- `signin-retry`: a token the Claude CLI refuses is asked again, as a refused key is.
- `signin-terminal`: the Claude sign-in is the CLI's own screen, then Duq's token question.

## Impact

Code: `internal/engine/adapter`, `internal/engine/claude`, `internal/engine/antigravity`, `internal/engine/native`,
`cmd/duq/login.go`, `test/integration`, `test/compose`, `AGENTS.md`, `README.md`, `go.mod`.

Stored: nothing new. The token stays in the file `credential` of the engine's directory on the volume `engine-data`,
its one place; the table `secrets` holds no row of it and `.env` holds no `CLAUDE_CODE_OAUTH_TOKEN`.

Deliberately absent: following the terminal's size, hiding the token, reading anything of the CLI's output, a second
run of the CLI's sign-in after a refused token, a time limit of the question, a fallback to any other sign-in.

Dependencies removed: `github.com/vito/midterm`, `github.com/muesli/cancelreader`, and whatever `go mod tidy` finds
unused after them. `github.com/creack/pty` stays for the integration tests' terminal.
