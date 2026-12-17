## Why

`duq login` with the engine `claude` reads the screen of `claude setup-token`, which has no machine mode: it takes the
link from the CLI's OSC 8 hyperlink, and, after the owner's code, the token or the text after `OAuth error: `. A CLI
version that writes either differently is never recognised, and the CLI does not exit: it waits for input. The sign-in
then waits forever, and the installer hangs with the duck turning and no word of what went wrong.

The owner approved one mechanism for this step only, as an explicit exception to the rule that names no timers: a time
limit on waiting for the CLI's output. When it passes, the sign-in stops with a clear error instead of hanging.

The owner also asked for a test that tells the project when the vendor changes the CLI's sign-in screen, run by the
pipeline against the real CLI, and for the reading of the CLI's screen to live in one place of the adapter, marked as
a workaround.

## What Changes

- After `claude setup-token` starts, `duq login` waits for its link at most `DUQ_ENGINE_SIGNIN_LINK_TIMEOUT` seconds
  (30 in `.env.example`).
- After the owner's code is typed, it waits for the token or the refusal of the code at most
  `DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT` seconds (120 in `.env.example`).
- The wait for the owner to paste the code has no limit.
- When a limit passes, the CLI is killed, nothing is kept, and `duq login` exits with status 1 and one of:
  - `duq: the Claude CLI 2.1.351 showed no sign-in link within 30 seconds: the output of the installed Claude CLI is
    not what Duq expects`
  - `duq: the Claude CLI 2.1.351 showed neither a token nor a refusal of the code within 120 seconds: the output of the
    installed Claude CLI is not what Duq expects`

  The version is the one the CLI's banner shows on its screen; without one the words are `the Claude CLI showed …`.
  The installer ends with that error as with any failed sign-in.
- `duq login` refuses to start without either variable or with a value that is not above zero, naming the variable.
- A contract test of the adapter, run by the pipeline's `Tests` step: it installs the Claude CLI with the adapter's own
  installer command into a temporary home, which is what an installation run at that moment gets, starts the
  adapter's sign-in on it up to the link, checks that the link is a claude.ai authorization address and that the
  version on the CLI's screen is the version the CLI reports, and stops the CLI. It completes no sign-in and needs no
  account. A vendor release that changes the link breaks the next pipeline run.
- Everything that depends on the CLI's screen is in `internal/engine/claude/signin.go`: the OSC 8 link, the version of
  the banner, the refusal text, the token pattern, the typed code and the time limits. The token pattern moves there
  from `claude.go`. A comment at its top says that it is a workaround, why, what breaks and which test detects it, and
  that it goes when the CLI offers a machine-readable sign-in.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `engine-claude`: the sign-in's waits for the CLI's output are bounded; the pipeline checks the sign-in link of the
  CLI an installation gets.

## Impact

- `internal/engine`: `Config` gets `SignInLinkTimeout` and `SignInOutcomeTimeout`.
- `internal/engine/claude`: the waits for the link and for the outcome of the code end at their limits with the errors
  above; the version is read off the CLI's screen.
- `internal/engine/claude`: `signin.go` holds every piece that reads the CLI's screen; a contract test against the
  real CLI.
- `cmd/duq`: `duq login` reads the two variables.
- `build/ci/Dockerfile`: `curl` in the CI environment image, which the vendor's installer command needs.
- `AGENTS.md`: the tests need the network to the CLI's vendor and `curl`.
- `deploy/.env.example`, `deploy/compose.yaml`: the two variables, passed to the core's container, where `duq login`
  runs.
- Libraries: none new. The standard `time`.
- Stored: nothing new.
- Deliberately absent:
  - A limit on the owner's wait at the code field: a person may take minutes; Ctrl-C ends it.
  - A limit of the check of the token: it is a step of the engine, already bounded by `DUQ_ENGINE_TIMEOUT`.
  - A retry after a limit passes: a CLI whose output Duq does not recognise will not change on a second try.
  - Running `claude --version` to name the version: one more process; the banner of the same screen shows it.
  - A limit for any other engine's sign-in, and for anything outside the sign-in.
  - A default inside the program: the values live in `.env.example`, as every other variable's.
  - A pinned CLI version, in the pipeline or in an installation: an installation takes the vendor's current release,
    so the test takes the same.
  - A scheduled pipeline run: the test runs on every push and pull request only (see the design's open question).
  - A live check of the refusal text and the token on the screen in the pipeline: they need a real account.
