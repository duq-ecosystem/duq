# signin-terminal Specification

## Purpose

The engine is signed in on the installer's terminal, never in a channel, and every link of Duq's screen is drawn
by one function.

## Requirements

### Requirement: The engine is signed in on the installer's terminal

`duq login` SHALL run the sign-in of the configured engine on its terminal: the runtime's own sign-in on its own
screen for `antigravity` and `claude`, then Duq's question of the token for `claude` and of the key for `native`. A
refused key or token SHALL be shown under the field, which stays (`signin-retry`); any other failure SHALL end it
with the status 1 and `duq: <error>`; Ctrl-C, with 130 and `duq: interrupted`. The core SHALL NOT sign its engine
in.

#### Scenario: A refused key ends the install command
- **GIVEN** the install command on a terminal with the engine `native` signed out
- **WHEN** the owner types a key the provider refuses into the field `API key of the model provider`
- **THEN** the terminal shows `the provider refused this key` under the field, which stays with the key, and the
  install command goes on once the key is replaced by one the provider accepts

### Requirement: Every link is drawn by one function of the screen
The pairing SHALL show its link through the one `Link` of the screen: `<prompt>:`, the whole link on the next row as one
run of characters that the terminal wraps itself, the hint line of `link-buttons`, and the QR code by the pairing's
rule. The link's rows SHALL NOT be written again while the owner uses it, and no mouse tracking mode or alternate screen
SHALL be turned on. The sign-in screen SHALL show no link.

#### Scenario: Pipeline: The link is one line the terminal wraps at 40, 80 and 120 columns
- **GIVEN** links of the forms of the pairing's link, of a short authorization link and of a long one, on terminals of
  40, 80 and 120 columns
- **WHEN** each is shown by the pairing, then its wait, while focus leaves and returns
- **THEN** the output without its hyperlink sequences holds the link once as one run of characters, the hyperlink
  carries the exact link, the rows under the prompt joined are the link and are the same after the wait, and no
  sequence turns on a mouse tracking mode or the alternate screen

### Requirement: The sign-in asks in Duq's field

Each value a sign-in asks for SHALL be asked in a field titled with the question that stays, with
`The answer is empty.` under it, while the answer is empty, and SHALL be given to the sign-in's check without the
spaces around it. Without a terminal the question SHALL be asked as the line `<question>: `, and an empty line SHALL
print `The answer is empty.` as a line and the question again.

#### Scenario: Pipeline: An empty answer is asked again
- **GIVEN** the styled sign-in screen and the plain one
- **WHEN** each is answered with an empty line, then with a code
- **THEN** the styled screen shows `The answer is empty.` under the field, the plain one prints it as a line, and
  the check of each is asked of the code alone

### Requirement: The core greets in the configured default channel
The core SHALL read `DUQ_DEFAULT_CHANNEL`, which `deploy/.env.example` sets to `telegram`, and SHALL refuse to
start, with the status 1 and one error line naming the variable, when it is absent or names no registered channel
adapter.

#### Scenario: Pipeline: The core refuses an unknown default channel
- **WHEN** the core starts with `DUQ_DEFAULT_CHANNEL=nothing`
- **THEN** it exits with the status 1 and
  `duq: DUQ_DEFAULT_CHANNEL: unknown channel "nothing": one of telegram`

### Requirement: signin-terminal is built of these packages
The capability SHALL be built of the port `adapter.Dialogue` (`internal/engine/adapter`), the command `duq login` of
`cmd/duq`, which builds the adapter's configuration and calls `provision.SignIn` (`internal/provision`), and the
sign-in screens of `internal/install/screen`, chosen by whether the input and the output are a terminal.
`internal/agent` and the channel adapters SHALL hold nothing of a sign-in.

#### Scenario: Pipeline: The application knows no sign-in
- **WHEN** a file of `internal/agent` or of `internal/channel` imports `internal/engine/adapter`,
  `internal/provision` or `internal/install/screen`
- **THEN** the linter fails the pipeline

### Requirement: The command duq login
`duq login` SHALL run the sign-in of the adapter named by `DUQ_ENGINE` and exit with 0, with 130 on an interruption
and with 1 on any other error. `duq login --status` SHALL exit with 0 when the adapter's sign-in is kept, with 3 when
it is not, and with 2 on an error; it SHALL ask neither a runtime nor a provider. It SHALL keep what the sign-in
obtains where `cmd/duq` decides in one place: the file for an adapter with a runtime, the store of secrets otherwise.

#### Scenario: Pipeline: An error of the status check exits with 2
- **WHEN** `duq login --status` runs with `DUQ_ENGINE=native`, its address and its time limit, and no
  `DUQ_POSTGRES_DSN`
- **THEN** it exits with 2 and one error line naming `DUQ_POSTGRES_DSN`

#### Scenario: Pipeline: A signed-out engine answers its status with 3
- **GIVEN** an engine adapter that keeps its sign-in, and none kept
- **WHEN** `duq login --status` is called through the program's function
- **THEN** it returns 3 and has written nothing

#### Scenario: Pipeline: The status of a kept sign-in asks no provider
- **GIVEN** an engine adapter without a runtime that keeps its sign-in, a key kept in the store of secrets, and a
  provider no request reaches
- **WHEN** `duq login --status` is called through the program's function
- **THEN** it returns 0 and has written nothing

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
`DUQ_DEFAULT_CHANNEL` (string; refused when empty or when it names no registered channel adapter). None has a default in
code.

#### Scenario: Pipeline: The sign-in refuses an unknown engine
- **WHEN** `duq login` runs with `DUQ_ENGINE=nothing`
- **THEN** it exits with 1 and the one error line
  `duq: DUQ_ENGINE: unknown engine "nothing": one of antigravity, claude, native`

### Requirement: The libraries of signin-terminal
The styled sign-in screen SHALL ask in a field of `charm.land/huh/v2`, run by `charm.land/bubbletea/v2` and styled
by `charm.land/lipgloss/v2`, and SHALL find a terminal by `golang.org/x/term`. The plain screen SHALL read lines by
`bufio`. No reading of keys, of a bracketed paste or of Ctrl-C SHALL be written by hand.

#### Scenario: Pipeline: The field's library is used by the screen only
- **WHEN** a file outside `internal/install/screen` imports `charm.land/huh/v2`
- **THEN** the linter fails the pipeline

### Requirement: The adapter's own question is asked by a flag of its own
`duq login --accepted` SHALL exit with 0 when the adapter's `SignedIn` reports true, with 3 when false, and with 2 on
an error; `SignedIn` may ask the adapter's runtime or its provider. A kept sign-in SHALL exist only for an adapter
that declares `Credentials`: `duq login --status` of any other SHALL exit with 2 and
`duq: DUQ_ENGINE: the engine keeps no sign-in`.

#### Scenario: Pipeline: An engine that keeps no sign-in has no status
- **GIVEN** an engine adapter with a runtime that keeps nothing of its sign-in, and a `DUQ_ENGINE_COMMAND` that does
  not exist
- **WHEN** `duq login --status` and `duq login --accepted` are each called through the program's function
- **THEN** the first returns 2 with `duq: DUQ_ENGINE: the engine keeps no sign-in` and has started nothing, and the
  second returns 2 with one line that begins with `duq: DUQ_ENGINE_COMMAND:`

#### Scenario: Pipeline: The adapter's question of a kept key reaches the provider
- **GIVEN** an engine adapter without a runtime that keeps its sign-in, a key kept in the store of secrets, and a
  provider no request reaches
- **WHEN** `duq login --accepted` is called through the program's function
- **THEN** it returns 2 with the error of the request to the provider

### Requirement: The port adapter.Dialogue asks until an answer is accepted

`adapter.Dialogue` SHALL offer `Ask`, which asks the owner a question until its check accepts the answer, given to
the check without the spaces around it and never empty, and returns the check's error or the question's; and
`Check` (`signin-outcome`). Ctrl-C at `Ask` SHALL return `install.ErrInterrupted`, which `duq login` ends on with
the status 130 and `duq: interrupted`.

#### Scenario: Pipeline: The plain dialogue gives its check the answer without its spaces
- **GIVEN** the plain sign-in screen whose input holds an empty line and then ` key `
- **WHEN** `Ask` is called with a question and a check
- **THEN** the check is asked of `key`, and never of an empty answer
