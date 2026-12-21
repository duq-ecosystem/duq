## REMOVED Requirements

### Requirement: The sign-in has no time limits
**Reason**: Its second sentence is a rule about the text of `deploy/.env.example` and `deploy/compose.yaml`, which no
test of this repository may read; what the owner observes was left unsaid.
**Migration**: The requirement `A sign-in waits for the owner without a time limit` states what the owner observes
and keeps both scenarios.

## ADDED Requirements

### Requirement: A sign-in waits for the owner without a time limit
`duq login` SHALL read no time limit of a sign-in and SHALL wait at a runtime's own screen and at Duq's question as
long as the owner takes; only the check of the answer is bounded, by `DUQ_ENGINE_TIMEOUT`. The installer SHALL drop
`DUQ_ENGINE_SIGNIN_LINK_TIMEOUT` and `DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT` from the `.env` of an older installation.

#### Scenario: Pipeline: The sign-in starts without time limits
- **WHEN** `duq login` runs without `DUQ_ENGINE_SIGNIN_LINK_TIMEOUT` and `DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT` and with a
  runtime that does not exist
- **THEN** it exits with the status 1 and one error line naming `DUQ_ENGINE_COMMAND`

#### Scenario: The installer drops the time limits of the sign-in
- **GIVEN** the production server whose `.env` holds `DUQ_ENGINE_SIGNIN_LINK_TIMEOUT` and
  `DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT`
- **WHEN** the install command runs there
- **THEN** its `.env` holds neither

### Requirement: signin-native-screens is built of these packages
The capability SHALL be built of `signin.go` of `internal/engine/claude` and of `internal/engine/antigravity`, each
the `Login` of its adapter, and of `adapter.Terminal` of `internal/engine/adapter`. No other file of the repository
SHALL start a runtime's sign-in, and `signin.go` of `claude` SHALL be the only file that reads a runtime's screen.
Their import rules are those of `engine-claude` and `engine-isolation`.

#### Scenario: Pipeline: The pseudo-terminal's libraries are used by the Claude adapter only
- **WHEN** a file outside `internal/engine/claude` and outside the tests of `test/integration` imports
  `github.com/creack/pty` or `github.com/vito/midterm`
- **THEN** the linter fails the pipeline

### Requirement: The owner's terminal given to a sign-in
`adapter.Terminal` SHALL hold `In *os.File`, the terminal's input, and `Out, Err io.Writer`. An adapter's `Login(ctx
context.Context, cfg Config, d Dialogue, t Terminal) error` SHALL run the runtime's own sign-in on `t` and Duq's check
in `d`, and SHALL return the runtime's failure as its error; it names `the Claude sign-in needs a terminal`, `the
Claude CLI printed no token` and `the Antigravity CLI ended its sign-in, but its status is signed out`.

#### Scenario: A Claude sign-in the owner abandons keeps nothing
- **GIVEN** the install command on a terminal with the engine `claude` signed out, at the CLI's own screen
- **WHEN** the owner ends the CLI there without completing its sign-in
- **THEN** `duq login` ends with a status other than 0, and the volume `engine-data` holds no file `credential`

### Requirement: What signin-native-screens stores
The capability SHALL store nothing of its own: the Claude token is kept by `adapter.Credentials` in the file
`credential` (`engine-isolation`), and the Antigravity sign-in by the CLI itself under its `HOME`, the engine's
directory. Nothing of a runtime's screen SHALL be written to a file, the log or the journal.

#### Scenario: A sign-in leaves the token in one file
- **GIVEN** the production installation signed in on the engine `claude` by the install command
- **WHEN** the volume `engine-data`, the log of the service `engine` and the output of the install command are
  searched for `sk-ant-`
- **THEN** only the file `credential` holds it

### Requirement: The configuration of signin-native-screens
`duq login` for an engine with a runtime SHALL read `DUQ_ENGINE`, `DUQ_ENGINE_COMMAND`, `DUQ_ENGINE_DIR`,
`DUQ_ENGINE_TIMEOUT` and `PATH`, as `engine-isolation` states them, and no other variable; a runtime that cannot be
started SHALL be told as `duq: DUQ_ENGINE_COMMAND: <error>`. The size of the pseudo-terminal is the owner's
terminal's, no variable.

#### Scenario: Pipeline: The sign-in of a runtime names the variable of a missing executable
- **WHEN** `duq login --status` runs with `DUQ_ENGINE=antigravity` and a `DUQ_ENGINE_COMMAND` that does not exist
- **THEN** it exits with 2 and one error line that begins with `duq: DUQ_ENGINE_COMMAND:`

### Requirement: The libraries of signin-native-screens
The Claude sign-in SHALL use `github.com/creack/pty`, `github.com/vito/midterm`, `github.com/charmbracelet/x/ansi`,
`github.com/muesli/cancelreader` and `golang.org/x/term` (`engine-claude`). The Antigravity sign-in SHALL use
`os/exec` alone: `agy login --no-browser` with the owner's terminal as its streams, then `agy login --status`.
Nothing of either CLI's dialogue SHALL be written by hand.

#### Scenario: Pipeline: The Antigravity adapter uses no terminal library
- **WHEN** a file of `internal/engine/antigravity` imports `github.com/creack/pty`, `github.com/vito/midterm` or
  `golang.org/x/term`
- **THEN** the linter fails the pipeline

### Requirement: The budget of signin-native-screens
Working code, without blank and comment lines, SHALL be at most: `internal/engine/claude/signin.go` 170 and
`internal/engine/antigravity/signin.go` 20, both counted in their packages' budgets (`engine-claude`,
`engine-isolation`), and `adapter.Terminal` 5, counted in `engine-native`. Their tests SHALL be at most 120 and 0
lines beside the code, and the two sign-in tests of `test/integration`.

#### Scenario: A pull request to a runtime's sign-in states its lines
- **WHEN** a pull request changes `signin.go` of `claude` or of `antigravity`
- **THEN** its description gives the file's lines of working code before and after, and the lead merges it only when
  it is not above its number here
