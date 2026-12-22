## MODIFIED Requirements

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

## ADDED Requirements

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
