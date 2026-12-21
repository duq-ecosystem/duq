## REMOVED Requirements

### Requirement: The setup dialogue in the channel is gone
**Reason**: It states an absence a past change left: the one migration never creates `sign_in_questions`, so its
test shows nothing, and `proto/buf.yaml` no longer names the retired file.
**Migration**: None. That the core signs no engine in, and that a sign-in asks only on the terminal, is the
requirement `The engine is signed in on the installer's terminal`.

## ADDED Requirements

### Requirement: signin-terminal is built of these packages
The capability SHALL be built of the port `adapter.Dialogue` (`internal/engine/adapter`), the command `duq login` of
`cmd/duq`, which builds the adapter's configuration and calls `provision.SignIn` (`internal/provision`), and the
sign-in screens of `internal/install/screen`, chosen by whether the input and the output are a terminal.
`internal/agent` and the channel adapters SHALL hold nothing of a sign-in.

#### Scenario: Pipeline: The application knows no sign-in
- **WHEN** a file of `internal/agent` or of `internal/channel` imports `internal/engine/adapter`,
  `internal/provision` or `internal/install/screen`
- **THEN** the linter fails the pipeline

### Requirement: The port adapter.Dialogue
`adapter.Dialogue` SHALL be `Ask(ctx context.Context, question string) (string, error)`, which returns the owner's
answer without the spaces around it and never an empty one, and `Check(ctx context.Context, run func(ctx
context.Context) error) error` (`signin-outcome`). Ctrl-C at `Ask` SHALL return `install.ErrInterrupted`, which
`duq login` ends on with the status 130 and `duq: interrupted`.

#### Scenario: Pipeline: The plain dialogue returns the answer without its spaces
- **GIVEN** the plain sign-in screen whose input holds an empty line and then ` key `
- **WHEN** `Ask` is called with the question `API key of the model provider`
- **THEN** it prints `API key of the model provider: ` twice and returns `key`

### Requirement: The command duq login
`duq login` SHALL run the sign-in of the adapter named by `DUQ_ENGINE` and exit with 0, with 130 on an interruption
and with 1 on any other error. `duq login --status` SHALL exit with 0 when the adapter's `SignedIn` reports true,
with 1 when false, and with 2 on an error. It SHALL keep what the sign-in obtains where `cmd/duq` decides in one
place: the file for an adapter with a runtime, the store of secrets otherwise.

#### Scenario: Pipeline: An error of the status check exits with 2
- **WHEN** `duq login --status` runs with `DUQ_ENGINE=native`, its address and its time limit, and no
  `DUQ_POSTGRES_DSN`
- **THEN** it exits with 2 and one error line naming `DUQ_POSTGRES_DSN`

### Requirement: What signin-terminal stores
The capability SHALL store nothing of its own. What a sign-in obtains is kept by `adapter.Credentials`: the row
`engine/native` of the table `secrets` (`engine-native`) or the file `credential` of the engine's directory
(`engine-isolation`). No question, answer or state of a sign-in SHALL be kept in a table: the database has no table
of a sign-in.

#### Scenario: An interrupted sign-in leaves nothing behind
- **GIVEN** the production server with the engine `native` signed out
- **WHEN** the install command is interrupted by Ctrl-C at `API key of the model provider`
- **THEN** the table `secrets` holds no row `engine/native`, and no table of the database holds a row of the sign-in

### Requirement: The configuration of signin-terminal
`duq login` SHALL read `DUQ_ENGINE`, and for an adapter without a runtime `DUQ_ENGINE_URL`, `DUQ_ENGINE_TIMEOUT`,
`DUQ_POSTGRES_DSN` and `DUQ_STORE_KEY`, each refused as the core refuses it. The core SHALL read
`DUQ_DEFAULT_CHANNEL` (string; refused when empty or when it names no channel the core runs). None has a default in
code.

#### Scenario: Pipeline: The sign-in refuses an unknown engine
- **WHEN** `duq login` runs with `DUQ_ENGINE=nothing`
- **THEN** it exits with 1 and the one error line `duq: DUQ_ENGINE: no engine adapter named "nothing"`

### Requirement: The libraries of signin-terminal
The styled sign-in screen SHALL ask in a field of `charm.land/huh/v2`, run by `charm.land/bubbletea/v2` and styled
by `charm.land/lipgloss/v2`, and SHALL find a terminal by `golang.org/x/term`. The plain screen SHALL read lines by
`bufio`. No reading of keys, of a bracketed paste or of Ctrl-C SHALL be written by hand.

#### Scenario: Pipeline: The field's library is used by the screen only
- **WHEN** a file outside `internal/install/screen` imports `charm.land/huh/v2`
- **THEN** the linter fails the pipeline

### Requirement: The budget of signin-terminal
The capability SHALL add no package. Its working code SHALL be at most: `adapter.Dialogue` 6 lines, counted in
`internal/engine/adapter`, and `native/signin.go` 45 lines, counted in `internal/engine/native` (`engine-native`);
`duq login` in `cmd/duq`, `provision.SignIn` and `Ask` of the two screens are counted in the budgets of their
packages (`install`). Its tests beside `native/signin.go` SHALL be at most 45 lines.

#### Scenario: A pull request to the sign-in on the terminal states its lines
- **WHEN** a pull request changes `native/signin.go` or `adapter.Dialogue`
- **THEN** its description gives the lines of working code of the package before and after, and the lead merges it
  only when they are not above that package's number
