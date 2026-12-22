## Context

`internal/engine/claude/signin.go` ran `claude setup-token` on a pseudo-terminal of its own sized by
`pty.GetsizeFull` of the owner's terminal, drew the CLI's output on a `midterm` screen of that size, and read the
token off it. The root cause of the production failure, shown by a throwaway unit test on the image `a3716e8`:

- `docker compose run` with a terminal starts the container's program while its terminal is 0 × 0 (checked with
  `stty size` in a container run by `docker compose run`: the first read fails or gives no size, a later one gives the
  real size).
- `midterm.NewTerminal(0, 0)` is a screen of one row whose width grows: a line feed on its last row scrolls nothing
  (`scrollUp` returns for a region of one row) and the next line is drawn over the row.
- The CLI's final frame, its token followed by `Store this token securely…` and two more lines, in one write, leaves
  on that row only the last line and the tail of the token: `untilToken.Write` sees no `sk-ant-`, so it keeps no token
  and passes the whole output, token included, to the owner's terminal. The same frame on a 50 × 190 or a 24 × 80
  screen is read whole and hidden.

## Decisions

- **The runtime's own sign-in and Duq's attempts are separate fields of the adapter.** `adapter.Adapter` gets
  `RuntimeSignIn func(ctx, cfg, t Terminal) error`, the runtime's own sign-in run once on the owner's terminal, nil
  for an adapter without one, and `Login func(ctx, cfg, d Dialogue) error` becomes one attempt of Duq's question and
  check, which `provision.SignIn` repeats after a refusal. `cmd/duq` `login` runs `RuntimeSignIn` when it is set, then
  `provision.SignIn` over `Login`. So a refused token is asked again without the CLI's sign-in again.
- **Claude.** `RuntimeSignIn` refuses an input that is not a terminal (`the Claude sign-in needs a terminal`), then
  runs `command(ctx, cfg, "", "setup-token")` with `t.In`, `t.Out`, `t.Err` as its standard streams; an exit that is
  not 0 is `the Claude sign-in failed: <exit>`. `Login` asks `Token the Claude CLI printed above` with `d.Ask`, then
  within `d.Check` makes one step of the CLI with the token on an engine of the configuration, closes it, and keeps
  the token with `cfg.Credentials.Save`. A step that ends with `errTokenRefused` (the CLI's `authentication_failed`,
  checked with CLI 2.1.335 and a made-up token) is an `adapter.RefusalError`. The engine of `Login` is built by
  `newEngine`, so the unit test gives it the scripted CLI of `process_test.go`.
- **Antigravity.** `RuntimeSignIn` is today's run of `agy login --no-browser`; `Login` is today's check of its status
  in `d.Check`. Nothing it does changes.
- **Native.** `RuntimeSignIn` is nil; `Login` loses its unused terminal parameter.
- **No time limit is added.** The sign-in had none of its own; the check of the token stays bounded by the engine's
  `DUQ_ENGINE_TIMEOUT`, as every step of the CLI is.
- **The token field shows its input**, as the key field does (`engine-native`): the token is already on the screen,
  printed by the CLI.

## Structure

- `internal/engine/adapter`: the field `RuntimeSignIn`, the new signature of `Login`.
- `internal/engine/claude`: `signin.go` holds `RuntimeSignIn`, `Login`, `tokenQuestion`, `errNoTerminal`; imports
  `golang.org/x/term` for the terminal check, nothing of `creack/pty`, `midterm`, `cancelreader` or `x/ansi`.
- `internal/engine/antigravity`, `internal/engine/native`: their `Login` split as above.
- `cmd/duq/login.go`: the runtime's own sign-in, then the attempts.
- `test/integration`: `terminal_test.go` deleted; `engines_test.go` calls `RuntimeSignIn` of both CLIs.
- `test/compose`: `signInQuestion` calls `Login` with the new signature.
- Libraries: no new one. `go mod tidy` removes what is left unused.

## Risks

- The token reaches the owner's terminal and its scrollback, as the CLI's documentation intends ("copy it and set it
  as the `CLAUDE_CODE_OAUTH_TOKEN` environment variable", code.claude.com/docs/en/authentication).
