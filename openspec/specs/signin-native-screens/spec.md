# signin-native-screens Specification

## Purpose

An engine whose runtime has a sign-in of its own is signed in on that runtime's own screen, shown on the owner's
terminal as the runtime draws it.

## Requirements

### Requirement: A runtime's own sign-in runs on its own screen
`duq login` with an engine whose runtime has a sign-in of its own (`claude`, `antigravity`) SHALL run that sign-in on
the owner's terminal, shown as the runtime draws it. Duq SHALL NOT read a link or the outcome of a code off its screen,
SHALL NOT draw a link or a field of the code for it, and SHALL NOT type into it. The only text Duq SHALL read off such
a screen is the Claude token, after the Claude CLI has exited.

#### Scenario: The owner signs the Claude engine in on the CLI's screen
- **GIVEN** the install command run over SSH on a terminal, with the engine `claude` signed out
- **WHEN** the sign-in step comes
- **THEN** the terminal shows the Claude CLI's own screen with its link and its field of the code, and no link or field
  of Duq's; the owner opens the CLI's link, enters the code into the CLI, and the command ends with
  `Duq is installed.`

#### Scenario: The owner signs the Antigravity engine in on the CLI's screen
- **GIVEN** the install command run over SSH on a terminal, with the engine `antigravity` signed out
- **WHEN** the sign-in step comes
- **THEN** the terminal shows the lines of `agy login --no-browser` with its link and its question of the code, and no
  link or field of Duq's; the owner opens the link, enters the code into the CLI, and the command ends with
  `Duq is installed.`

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

### Requirement: The sign-in has no time limits
`duq login` SHALL read no time limit of a sign-in. `deploy/.env.example` and `deploy/compose.yaml` SHALL hold neither
`DUQ_ENGINE_SIGNIN_LINK_TIMEOUT` nor `DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT`.

#### Scenario: Pipeline: The sign-in starts without time limits
- **WHEN** `duq login` runs without `DUQ_ENGINE_SIGNIN_LINK_TIMEOUT` and `DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT` and with a
  runtime that does not exist
- **THEN** it exits with the status 1 and one error line naming `DUQ_ENGINE_COMMAND`

#### Scenario: The installer drops the time limits of the sign-in
- **GIVEN** the production server whose `.env` holds `DUQ_ENGINE_SIGNIN_LINK_TIMEOUT` and
  `DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT`
- **WHEN** the install command runs there
- **THEN** its `.env` holds neither
