## Context

`claude.Login` (change `claude-signin-link`) runs `claude setup-token` on a pseudo-terminal of its own and has three
waits:

1. `signIn.link`: for the first OSC 8 hyperlink in what the CLI wrote.
2. `Screen.Code`: for the owner to paste the code of the page.
3. `signIn.token`, inside `Screen.Wait`: for a row with `OAuth error: `, or for the end of the CLI's output, after
   which the token is read off its screen.

Waits 1 and 3 end only on a condition on the CLI's output, on its end, or on Ctrl-C. A CLI version that writes the
link or the refusal differently, and does not exit, leaves them waiting forever.

Measured on the development machine with the Claude CLI 2.1.335, `claude setup-token` on a pseudo-terminal of 40 × 120
with exactly the adapter's environment and a fresh configuration directory each run, from the start of the process to
a whole OSC 8 hyperlink in its output, ten runs: 0.24 to 0.32 seconds. No network exchange happens before the link.

From typing a made-up code and a carriage return to `OAuth error` on the screen, fifteen runs: twelve 0.27 to
0.33 seconds, two 5.3 seconds, one 10.5 seconds. The steps of about five seconds look like retries of the exchange by
the CLI. The exchange with a real code goes to the same endpoint; a sign-in was not completed to measure it.

How a Claude CLI reaches an installation: the installer runs the adapter's `Setup.Install`,
`curl -fsSL https://claude.ai/install.sh | bash`, on the host, once; a second run keeps an executable that is already
there. The vendor's script takes no version argument from Duq, so it installs the vendor's current release of its
`latest` channel (on 16 Dec 2026: `latest` 2.1.351, `stable` 2.1.345; the script installed 2.1.351). The adapter runs
the CLI with `DISABLE_AUTOUPDATER=1`, so an installation keeps the version it got. Measured with 2.1.351, the link is
shown in 0.10 to 0.14 seconds, and as fast with the network cut off (`unshare -rn`): printing the link needs no
network. The vendor's installer needs it (about 300 MB, 20 seconds on the development machine).

The vendor documents no machine-readable sign-in: `claude setup-token --help` lists no option but `--help`, and the
authentication page of the Claude Code documentation
(https://code.claude.com/docs/en/authentication#generate-a-long-lived-token) says that the token prints to the
terminal after the browser approval and is not saved anywhere.

## Goals / Non-Goals

**Goals:** a CLI whose output Duq does not recognise ends the sign-in with an error that says so, within a bounded
time; a normal sign-in is not cut short.

**Non-Goals:** recognising a new output format; bounding the owner; any other engine.

## Decisions

### D-1. What is bounded

- Wait 1, from the start of `signIn.link` (right after the CLI is started) to the hyperlink: at most
  `Config.SignInLinkTimeout`.
- Wait 3, from the start of `signIn.token` (right after the code and the carriage return are written) to the refusal
  or the end of the CLI's output: at most `Config.SignInOutcomeTimeout`. The wait for the CLI's exit after its output
  has ended, the reading of the token and its check by one step (bounded by `Config.Timeout`) are outside it.
- Wait 2, the owner at the code field, has no limit.

### D-2. The mechanism

`signIn` gets the field `after func(time.Duration) <-chan time.Time`, `time.After` in `startSignIn`. `signIn.wait`
takes the limit, calls `s.after(limit)` once, and adds its channel to the `select` it already has over the CLI's
writes, the end of its output and the context. The condition is checked before each `select`, so output that arrives
in time is never lost to the limit. When the channel fires first, `wait` returns `errTimeLimit`. No other timer, poll
or retry.

Tests give `signIn` an `after` that records the limit and returns a channel the test fires: the fake clock.

### D-3. Configuration

| Variable | `.env.example` | Rule |
|---|---|---|
| `DUQ_ENGINE_SIGNIN_LINK_TIMEOUT` | `30` | Seconds a sign-in that reads its runtime's screen waits for the runtime's link; above zero. |
| `DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT` | `120` | Seconds it waits, after the code is typed, for the runtime's token or refusal; above zero. |

- `30`: about a hundred times the slowest measured 0.32 seconds, room for a slow server's disk and CPU on the first
  start of the CLI, and short enough that the owner learns of the failure within half a minute.
- `120`: a judgement. The outcome needs a network exchange with the vendor; the slowest measured refusal took 10.5
  seconds with what looks like two retries. Two minutes leave room for more retries on a slow network and are still a
  wait the owner sees end.

The values have one source, `.env.example`; the installer writes them into `.env` as every other variable, and a
second run of the install command adds them to an existing `.env`. `deploy/compose.yaml` passes them to the core's
container with `${…:?}`. `cmd/duq` `Login` reads them in a struct of its own, `signInConfig`, before anything else
of the sign-in, refuses a value not above zero with `<VARIABLE>: not above zero: <n>`, and sets
`engine.Config.SignInLinkTimeout` and `SignInOutcomeTimeout`. The core and `duq login --status` do not read them.

### D-4. The errors

`errUnexpectedOutput` = `the output of the installed Claude CLI is not what Duq expects`. On `errTimeLimit`:

- `link`: `fmt.Errorf("%s showed no sign-in link within %.0f seconds: %w", s.cli(), limit.Seconds(), errUnexpectedOutput)`
- `token`: `fmt.Errorf("%s showed neither a token nor a refusal of the code within %.0f seconds: %w", s.cli(), limit.Seconds(), errUnexpectedOutput)`

`s.cli()` is `the Claude CLI <version>` when a row of the CLI's screen matches `Claude Code v(\d+(?:\.\d+)+)` (the
banner `Welcome to Claude Code v2.1.351`), and `the Claude CLI` otherwise.

`Login`'s deferred `close` then kills the CLI, closes the pseudo-terminal and waits for the copy and the exit: no
process is left. Nothing is kept. `duq login` prints `duq: <error>` and exits with 1; the installer ends with it as with
any failed sign-in.

### D-5. One place for the CLI's screen

`internal/engine/claude/signin.go` holds every piece that depends on what `claude setup-token` draws, and nothing
else in the repository reads that screen: the OSC 8 link, the banner's version, the refusal mark, the token pattern
(`tokenText`, `tokenRest`, `printedToken` and `errNoToken` move there from `claude.go`), the typed code with its
carriage return, and the time limits of D-1. A comment at the top of the file says
factually: this is a workaround; `claude setup-token` has no machine-readable mode (its `--help` lists no option, the
authentication page of the documentation says the token is only printed); a CLI that changes how it shows the link,
the refusal or the token makes the sign-in stop at a limit with the errors of D-4; the contract test of D-6 detects a
change of the link, and the unit tests on the recorded output hold the rest; the file is to be removed when the CLI
offers a machine-readable sign-in. The sign-in tests move from `process_test.go` to `signin_test.go`.

`Login` starts the sign-in through `begin(ctx, cfg, size)`, which starts the CLI on its pseudo-terminal and waits for
the link, stopping the CLI on an error: the same function the contract test calls.

### D-6. The contract test against the real CLI

`TestTheInstalledCLIShowsItsSignInLink` in `internal/engine/claude`, in the pipeline's step `Tests` like every other
test:

1. Runs `sh -c <Adapter().Setup.Install>` with `HOME` a temporary directory, as the installer runs it, and takes the
   executable at `<home>/<Setup.Executable>`. So the version under test is the one an installation run at that moment
   gets; neither side pins one. The CI environment image gets `curl`, which that command needs; the step's container
   has the runner's network (`.github/ci/in-environment`, `--network host`).
2. Calls `begin` with a configuration of that executable, a temporary `Dir`, the link limit of `deploy/.env.example`
   (the one source of the value) and a terminal of 40 × 120.
3. Checks that the link parses as `https://claude.ai/oauth/authorize` with a query, and that the version on the CLI's
   screen equals the first word of `<CLI> --version`.
4. Stops the CLI with `close`. No code is typed, no sign-in completes, no account is used.

It is not an imitation of the CLI (`A-14`): it runs the vendor's own release.

What it detects: the CLI no longer shows its link as an OSC 8 hyperlink within the limit, the link's address
changes, the banner no longer shows the version, the vendor's installer or its executable path changes.

What it does not detect: the refusal text, the token on the screen, and how the CLI takes the typed code: they come
after a code, which needs a real account. They are held by the unit tests on the recorded output of 2.1.351 and
verified on the production installation. Nor does it detect a change before the next pipeline run, or a change in an
older version that an existing installation keeps.

## Open Questions

- The pipeline runs on push and pull request only. A vendor release is detected at the next run after it, not when
  it ships. A scheduled run of the pipeline would detect it within its period; it is a mechanism this change does not
  name and is left to the owner.

## Alternatives (not taken)

- **One variable for both waits**: the link would take as long to fail as the network exchange is allowed.
- **A limit on the whole sign-in**: it would bound the owner at the code field.
- **Pinning the CLI version in the pipeline**: the test would pass while installations get a newer CLI.
- **The CLI in the CI environment image**: the image is rebuilt only when its inputs change, so it would hold an old
  release.
- **`testing/synctest` instead of an injected `after`**: the copy goroutine blocks on a pseudo-terminal read, which is
  not durably blocking, so the bubble's clock would not advance with a real process; an injected channel is explicit.

## Testing

- `internal/engine/claude`, unit tests with the fake `after` and the recorded output of the real CLI 2.1.351 (not a
  program that imitates it):
  - the output up to before its hyperlink, the limit fired: `link` returns the link error naming `2.1.351` and 30
    seconds, wrapping `errUnexpectedOutput`; the limit given to `after` is the configured one;
  - the whole output, the limit not fired: `link` returns the link;
  - the screen with the link, the limit fired: `token` returns the outcome error naming the version;
  - output without a banner: the error says `the Claude CLI showed`.
- `internal/engine/claude`, the contract test of D-6 against the CLI the vendor's installer gives at the time of the
  run.
- `test/e2e`: `duq login` with each variable `0`, and without it, exits with 1 and an error naming the variable.
- On the production installation: the limits do not cut a normal sign-in, and an owner who waits at the code field
  longer than both limits still signs in. A limit passing cannot be caused there without another CLI version; it is
  verified by the unit tests above.

## Risks / Trade-offs

- A server so slow that the CLI needs more than 30 seconds to show its link, or a network that needs more than two
  minutes for the exchange, ends the sign-in with the error; the owner can raise the variable in `.env` and run the
  install command again.
- A CLI that changes its banner loses only the version in the error, and fails the contract test.
- The contract test needs the vendor's download service: an outage of it fails the pipeline. A vendor release fails
  a pull request that changed nothing of the adapter; that is the signal the test is for.
- The download adds seconds to the `Tests` step of a push to `master`, whose job is stopped at two minutes.
- The time limit uses `time.After`, which the linter forbids elsewhere: the one use carries a `nolint` that names this
  change.
