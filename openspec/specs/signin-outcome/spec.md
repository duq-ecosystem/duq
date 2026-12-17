# signin-outcome Specification

## Purpose

While Duq checks the outcome of a sign-in, the terminal shows that it is checking, and then the outcome.

## Requirements

### Requirement: The check of the answer is shown while it runs
After the native key is submitted, or the Claude or Antigravity CLI's own sign-in has ended, the sign-in
screen SHALL show the steps' spinner with `Checking the answer` while Duq checks the outcome (the key with the
provider, the Claude token by a CLI step, the Antigravity sign-in by `agy login --status`), then `✓ Signed in`
or `✗ Checking the answer` and the refusal or error; without a terminal, the line `Signed in` after a success. Ctrl-C
during the check SHALL end it with `duq: interrupted`.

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

#### Scenario: The terminal is not silent while the Claude token is checked
- **GIVEN** the install command on a terminal with the engine `claude` signed out
- **WHEN** the owner has entered the code of the page into the CLI and the CLI has shown its token and exited
- **THEN** `Checking the answer` with the turning spinner is shown until `✓ Signed in`
