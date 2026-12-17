# signin-outcome Specification

## Purpose

TBD - created by archiving change signin-outcome. Update Purpose after archive.

## Requirements

### Requirement: The Claude CLI is given the code so that it submits it
`duq login` with the engine `claude` SHALL type the owner's code to the CLI, wait until the CLI has drawn something
after it, and only then type Enter, so that the CLI submits the code instead of taking Enter as pasted text. The wait
SHALL be within `DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT`, together with the wait for the outcome.

#### Scenario: Pipeline: The code is typed before Enter
- **GIVEN** a Claude sign-in at the CLI's field of the code
- **WHEN** the owner's code is typed and the CLI draws nothing after it until the outcome limit passes
- **THEN** no Enter was typed, and the sign-in ends with the outcome limit's error

#### Scenario: Pipeline: Enter follows the CLI's drawing of the code
- **GIVEN** a Claude sign-in at the CLI's field of the code
- **WHEN** the owner's code is typed and the CLI draws it
- **THEN** Enter is typed, and the recorded refusal of the CLI 2.1.351 that follows ends the attempt as a refusal

#### Scenario: Pipeline: The installed CLI refuses a made-up code
- **GIVEN** the Claude CLI that the adapter's installer command gives at the time of the run
- **WHEN** the adapter's sign-in gets its link and types a made-up code of the form `<part>#<part>`
- **THEN** the attempt ends as a refusal of the code within the outcome limit of `.env.example`

#### Scenario: The owner's Claude code is submitted
- **GIVEN** the install command on a terminal with the engine `claude` signed out
- **WHEN** the owner opens the link, authorizes, pastes the code of the page and presses Enter
- **THEN** the terminal shows `✓ Signed in`, and the command ends with `Duq is installed.`

### Requirement: The check of the answer is shown while it runs
After the owner submits the code or the key of a sign-in, the sign-in screen SHALL show, for every engine, the spinner
of the installer's steps with `Checking the answer` until the outcome; then `✓ Signed in` after a success, or
`✗ Checking the answer` followed by the refusal or the error. Without a terminal, `Signed in` SHALL be printed as a line
after a success. Ctrl-C during the check SHALL end it with `duq: interrupted`.

#### Scenario: Pipeline: The styled screen shows the check and its outcome
- **GIVEN** the styled sign-in screen
- **WHEN** a check runs and succeeds, and another runs and fails
- **THEN** the screen shows `Checking the answer` while each runs, then `✓ Signed in` for the first and
  `✗ Checking the answer` for the second

#### Scenario: Pipeline: The plain screen prints the outcome
- **GIVEN** the plain sign-in screen
- **WHEN** a check runs and succeeds
- **THEN** it prints `Signed in` as a line

#### Scenario: Pipeline: The native key is checked inside the dialogue's check
- **GIVEN** the native engine's sign-in
- **WHEN** the owner types a key
- **THEN** the key is checked with the provider inside the dialogue's check

#### Scenario: The terminal is not silent while the Claude code is checked
- **GIVEN** the install command on a terminal with the engine `claude` signed out
- **WHEN** the owner pastes the code of the page and presses Enter
- **THEN** `Checking the answer` with the turning spinner is shown until `✓ Signed in`

### Requirement: A Claude sign-in whose limit passes names what the CLI showed
When a time limit of the Claude sign-in passes, the error SHALL end with `; the CLI's screen: ` and the non-empty rows
of the CLI's screen, trimmed and joined by ` | `, in which every run of 20 or more characters of `A–Z a–z 0–9 _ - # *`
is replaced by `[masked]`, so that no token, code or link parameter is shown.

#### Scenario: Pipeline: The outcome limit error carries the masked screen
- **GIVEN** a Claude sign-in at the CLI's field, the code typed and drawn masked by the CLI
- **WHEN** the outcome limit passes
- **THEN** the error names the CLI's version and the limit, wraps the unexpected-output error, holds
  `Paste code here if prompted`, and holds neither the code, nor its last characters, nor the link's parameter

#### Scenario: Pipeline: A token on the screen is masked
- **GIVEN** a screen of the CLI with a subscription token on it
- **WHEN** the screen is named in an error
- **THEN** the token is replaced by `[masked]`
