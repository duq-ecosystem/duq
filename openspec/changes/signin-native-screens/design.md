## Context

Before `claude-signin-link` (commit `68554b9`), `claude.Login` ran `claude setup-token` on a pseudo-terminal of the size
of the owner's terminal, passed the owner's input and the CLI's output through, and read only the printed token off the
screen the CLI left; `antigravity.Login` ran `agy login --no-browser` with the owner's standard streams. The five
changes after it moved both sign-ins onto Duq's screen. This change returns both to the CLIs' own screens, on the
current port: the dialogue of Duq's screen (`Ask`, `Check`) and the database store of the Claude token stay.

Measured with the installed CLIs on the development machine (Claude CLI 2.1.335, `agy` 1.5.32):

- `claude setup-token --help` lists no option but `--help`. The Claude Code documentation
  (https://code.claude.com/docs/en/cli-reference#cli-commands) says of `setup-token`: it "prints the token to the
  terminal without saving it", and the authentication page
  (https://code.claude.com/docs/en/authentication#generate-a-long-lived-token) says it "does not save the token
  anywhere".
- `agy login --help` documents `--no-browser` and `--status`; `agy login --status` exits with 0 when signed in and 1
  when not (`antigravity.SignedIn` already relies on it). `agy login --no-browser` prints plain lines: the link, the
  question `Paste the authorization code (or full callback URL) and press Enter:`, and for a made-up code
  `Error: token exchange failed: …` with a non-zero exit.

## Goals / Non-Goals

**Goals:** both CLIs sign in on their own screens on the owner's terminal; Duq reads off a CLI's screen only what has
no other source; everything that served the redrawn dialogue is gone; the pipeline still proves, without an account,
that each installed CLI starts its own sign-in through the adapter on the owner's terminal.

**Non-Goals:** a sign-in of the Claude CLI that keeps its own credentials (`claude auth login`), which is a question to
the owner; handling a resize of the owner's terminal during the sign-in; any change to the native engine's question.

## Decisions

### D-1. Claude: `setup-token` on a pseudo-terminal of the owner's size; the token is the one thing read

`claude.Login(ctx, cfg, d, t)`:

1. When `t.In` is not a terminal (`term.IsTerminal`), it fails with `the Claude sign-in needs a terminal` without
   starting the CLI.
2. It starts `claude setup-token` (the adapter's `command`, without a token) with `pty.StartWithSize` at the size of
   `t.In` (`pty.GetsizeFull`), puts `t.In` into raw mode (`term.MakeRaw`) and restores it at the end, copies `t.In` to
   the pseudo-terminal, and copies the pseudo-terminal to `t.Out` and to a `midterm` screen of the same size. The copy
   of the owner's input cannot be cancelled and ends with the process, as before `68554b9`. The end of the CLI's
   output is the read error `EIO` of the pseudo-terminal; then the CLI's exit is waited for, and an exit with an error
   is the sign-in's error.
3. `printedToken` reads the last subscription token (`sk-ant-oat…`) off the rows of the screen the CLI left, joining
   the rows right below it that hold nothing but characters of a token (the CLI wraps a token on a narrow terminal).
   No token is `the Claude CLI printed no token`.
4. Inside `d.Check` it checks the token by one step of the CLI with it and keeps it in `cfg.Credentials`.

Why the reading of the token cannot go: `setup-token` has no machine-readable mode and does not save the token (the
documentation above), and the token is what the engine runs with (`CLAUDE_CODE_OAUTH_TOKEN`, kept in the table
`credentials`). Its only source is the CLI's screen. It is read once, after the CLI has exited, from the whole final
screen, so it depends neither on timing nor on any other text of the CLI. `signin.go` keeps the comment that names it
a workaround, with this reason.

Duq types nothing into the CLI: the owner's keys reach it as the owner types them, Ctrl-C among them (the CLI handles
it itself). This is why the code and Enter of `signin-outcome` need no handling any more.

### D-2. Antigravity: the owner's standard streams, the status decides

`antigravity.Login(ctx, cfg, d, t)` runs `agy login --no-browser` (the adapter's `command`: the engine's directory and
environment) with `t.In`, `t.Out`, `t.Err` as its standard input, output and error, and no pseudo-terminal of Duq's:
Duq reads nothing of its output, so the CLI is given the owner's terminal itself and draws on it as it does in a
shell. An exit with an error ends the sign-in with `the Antigravity sign-in failed: <exit>`; the CLI's own text of why
is on the terminal above. After an exit with 0, inside `d.Check`, `SignedIn` (`agy login --status`) decides: 0 is a
success, 1 is `the Antigravity CLI ended its sign-in, but its status is signed out`, another exit is its error.

Ctrl-C on the CLI's question is a signal to the terminal's foreground processes: the CLI ends, and `duq login`'s
signal context ends it as an interrupt (status 130, `duq: interrupted`), as at Duq's own question.

### D-3. The port

- `engine.Dialogue` is `Ask` and `Check`. `Link` is removed: no engine shows a link on Duq's screen.
- `engine.Terminal{In *os.File; Out, Err io.Writer}` is the owner's terminal. `Adapter.Login` is
  `func(ctx, cfg Config, d Dialogue, t Terminal) error`; `native` ignores `t`, `claude` and `antigravity` use both.
- `engine.Refusal` stays: the native key refused by the provider. Its comment no longer names a code.
- `engine.Config` loses `SignInLinkTimeout` and `SignInOutcomeTimeout`.
- `screen.SignIn` loses `Link`; `Ask`, `Refused` and `Check` stay. The screen's `Link` itself stays for the pairing.
- `duq login` passes `engine.Terminal{os.Stdin, os.Stdout, os.Stderr}` and no longer reads the two limits.
  `signInUntilAccepted` stays for the native key.

### D-4. The pipeline's tests of the installed CLIs

Each test installs its CLI with the adapter's installer command into a temporary home, opens a pseudo-terminal pair
(`pty.Open`) of 50 × 200, and runs the adapter's `Login` with the pair's terminal side as the owner's terminal. The
test reads the other side until the expected text has appeared: a wait for a condition on the CLI's output, bounded by
the test's own deadline, with no timer of its own.

- `claude`: the owner's terminal shows `https://claude.ai/oauth/authorize?`; the test then cancels the sign-in's
  context, which stops the CLI, and requires `Login` to fail and to have kept nothing. It proves that the installed CLI
  still has `setup-token`, starts it with the adapter's environment, and draws its sign-in on the owner's terminal
  through the adapter. The token's form is held by the unit test of `printedToken` on a recorded frame; a real token
  needs an account.
- `antigravity`: the owner's terminal shows the Google authorization link with `redirect_uri` on
  `antigravity.google` and the CLI's question; the test types a made-up code and Enter, the terminal shows the CLI's
  `Error:` line, `Login` fails as the CLI's failed sign-in, and `SignedIn` reports signed out. It proves the whole path
  of the adapter without an account: the streams, the exit, and the status.

Neither test names an adapter outside its package.

### D-5. Removed

- `internal/engine/claude/signin.go`: `begin`, `signIn` and its waits, `hyperlink`, `refusal`, `masked`, `cli`,
  `submit`, `outcome`, the screen size constants, `linkPrompt`, `codeQuestion`, `errNoLink`, `errCodeRefused`,
  `errUnexpectedOutput`, `errTimeLimit`, `bannerVersion`, `hyperlinkSequence`, `refusalMark`, `secretText`; its tests
  but the two of `printedToken`; `testdata/`.
- `internal/engine/antigravity/signin.go`: everything but `Login`; `signin_test.go`; `testdata/`.
- `cmd/duq/login.go`: `signInConfig`.
- `deploy/.env.example`, `deploy/compose.yaml`: the two limits. `test/e2e`: their two tests.
- `internal/install/screen`: the test of the sign-in's link and the sign-in's flow of the wrapping test.
- `.golangci.yaml`: `github.com/creack/pty` leaves the imports allowed to the Antigravity adapter;
  `golang.org/x/term` (already a dependency of the module, used by the screen) joins those of the Claude adapter, for
  the terminal check and raw mode of D-1.

## Risks / Trade-offs

- A Claude CLI that changes the form of its printed token breaks the sign-in with `the Claude CLI printed no token`
  after the owner has signed in; the pipeline cannot see it without an account. The owner's question about
  `claude auth login` is the way out of this last reading.
- Without a terminal on the installer's input the Claude sign-in fails at once; the Antigravity sign-in runs with the
  streams it is given.
