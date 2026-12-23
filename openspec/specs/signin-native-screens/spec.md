# signin-native-screens Specification

## Purpose

An engine whose runtime has a sign-in of its own is signed in on that runtime's own screen, shown on the owner's
terminal as the runtime draws it.

## Requirements

### Requirement: A runtime's own sign-in runs on its own screen
`duq login` with an engine whose runtime has a sign-in of its own (`claude`, `antigravity`) SHALL run that sign-in
once on the owner's terminal, given as its standard streams, shown as the runtime draws it. Duq SHALL NOT read
anything off its screen, SHALL NOT draw a link or a field of the code for it, and SHALL NOT type into it. What Duq
shows of that sign-in is the steps above it (`The steps of a runtime's sign-in are shown before it runs`) and its own
question or check under it.

#### Scenario: The owner signs the Claude engine in on the CLI's screen
- **GIVEN** the install command run over SSH on a terminal, with the engine `claude` signed out
- **WHEN** the sign-in step comes
- **THEN** the terminal shows the steps of the sign-in, then the Claude CLI's own screen with its link and its field of
  the code, and no link or field of Duq's; the owner opens the CLI's link and enters the code into the CLI, which
  prints the token; then Duq's field `Paste the token the Claude CLI printed above` follows under it, the owner pastes
  the token, and the command ends with `Duq is installed.`

#### Scenario: The owner signs the Antigravity engine in on the CLI's screen
- **GIVEN** the install command run over SSH on a terminal, with the engine `antigravity` signed out
- **WHEN** the sign-in step comes
- **THEN** the terminal shows the steps of the sign-in, then the lines of `agy login --no-browser` with its link and its
  question of the code, and no link or field of Duq's; the owner opens the link, enters the code into the CLI, and the
  command ends with `Duq is installed.`

### Requirement: The Antigravity sign-in is decided by the CLI's status
`duq login` with the engine `antigravity` SHALL run `agy login --no-browser` with the engine's environment, with the
owner's terminal as its standard streams. After an exit with 0, the sign-in SHALL succeed when `agy login --status`
exits with 0, and SHALL otherwise fail with `the Antigravity CLI ended its sign-in, but its status is signed out`. Any
other exit SHALL end `duq login` with the status 1 and `duq: the Antigravity sign-in failed: <exit>`, under the CLI's
own text.

#### Scenario: Pipeline: The installed Antigravity CLI signs in on the owner's terminal
- **GIVEN** the Antigravity CLI installed by the adapter's installer command into a temporary home
- **WHEN** the adapter's sign-in runs with a pseudo-terminal as the owner's terminal, and a made-up code is typed there
  after the CLI's question
- **THEN** that terminal shows a link `https://accounts.google.com/o/oauth2/auth?…` whose `redirect_uri` is on
  `antigravity.google`, then the CLI's own refusal of the code; the sign-in fails as the CLI's failed sign-in, and
  `agy login --status` reports signed out

### Requirement: Ctrl-C ends the Antigravity sign-in
Ctrl-C at the question of `agy login --no-browser` SHALL end `duq login` with the status 130 and `duq: interrupted`.

#### Scenario: Ctrl-C ends the Antigravity sign-in
- **GIVEN** the install command on a terminal with the engine `antigravity` signed out, at the CLI's question of the
  code
- **WHEN** the owner presses Ctrl-C
- **THEN** the command ends with the status 130 and `duq: interrupted` once, on a line of its own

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
`adapter.Terminal` SHALL carry the owner's terminal: its input file and its output and error streams. An adapter's
`Login` SHALL run the runtime's own sign-in on that terminal and Duq's check in the `Dialogue` it is given, and SHALL return the runtime's failure as its error; it names `the Claude sign-in needs a terminal`, `the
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
- **WHEN** `duq login --accepted` runs with `DUQ_ENGINE=antigravity` and a `DUQ_ENGINE_COMMAND` that does not exist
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

### Requirement: The steps of a runtime's sign-in are shown before it runs
`duq login` SHALL show the steps an engine adapter declares of its runtime's own sign-in on Duq's sign-in screen
before that sign-in starts: the line `The steps of this sign-in:`, each step on a line as `<n>. <step>`, numbered
from 1, and an empty line. The styled screen SHALL show the heading bold in the accent colour. An adapter that
declares no steps SHALL be shown nothing. Neither `cmd/duq` nor the screen SHALL name an adapter.

#### Scenario: Pipeline: The steps of a runtime's sign-in are shown before it runs
- **GIVEN** each engine adapter that declares steps, with a runtime that does not exist
- **WHEN** `duq login` runs without a terminal
- **THEN** its standard output holds the heading, the adapter's steps numbered and an empty line, and nothing else, and
  it exits with the status 1

#### Scenario: Pipeline: The styled screen shows the steps of a sign-in numbered under their heading
- **GIVEN** the styled sign-in screen
- **WHEN** it is given two steps, and a line is written after it
- **THEN** the terminal shows `The steps of this sign-in:`, `1. ` and the first step, `2. ` and the second, a row each,
  then an empty row, then the line

#### Scenario: Pipeline: The plain screen prints the steps of a sign-in as lines
- **GIVEN** the plain sign-in screen
- **WHEN** it is given two steps
- **THEN** it prints `The steps of this sign-in:`, the two numbered steps and an empty line, four lines

#### Scenario: Pipeline: A sign-in without steps shows nothing
- **WHEN** the styled and the plain sign-in screens are given no steps
- **THEN** neither shows anything

### Requirement: The Antigravity sign-in tells its steps before the CLI's screen
The Antigravity adapter SHALL declare the steps of its runtime's sign-in, which `duq login` shows before
`agy login --no-browser` starts:

1. `The Antigravity CLI shows a link. Open it in a browser and sign in.`
2. `Paste the authorization code the page gives into the CLI.`
3. `Duq checks the sign-in right after.`

#### Scenario: The owner is told the steps of the Antigravity sign-in before the CLI's screen
- **GIVEN** the install command run over SSH on a terminal, with the engine `antigravity` signed out
- **WHEN** the sign-in step comes
- **THEN** the terminal shows `The steps of this sign-in:` and the three steps of the Antigravity adapter, numbered, a
  row each, then an empty row, then the lines of `agy login --no-browser`
