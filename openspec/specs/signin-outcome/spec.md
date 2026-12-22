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

### Requirement: signin-outcome is built of these packages
The capability SHALL be built of the method `Check` of the port `adapter.Dialogue` (`internal/engine/adapter`), its
two implementations in `internal/install/screen` (the styled screen and the plain one), and the one call of `Check`
in each adapter's `Login`. An adapter SHALL print nothing about the outcome itself, and the screen SHALL know no
engine: its texts `Checking the answer` and `Signed in` are the same for every one.

#### Scenario: Pipeline: The screen of a sign-in imports no engine adapter
- **WHEN** a file of `internal/install/screen` imports `internal/engine/registry` or an engine adapter
- **THEN** the linter fails the pipeline

### Requirement: The check of a dialogue
`Check` of a dialogue SHALL call the work it is given once, with a context that ends when the caller's ends or the
owner interrupts, show that the answer is being checked while the work runs, show the outcome, and return the work's
error unchanged, so that a `RefusalError` stays one to `errors.As`. It names no error of
its own but the interruption.

#### Scenario: Pipeline: The check returns the error of what it ran
- **GIVEN** the plain sign-in screen
- **WHEN** a check runs a function that returns a `RefusalError`
- **THEN** the check returns an error that is a `RefusalError` to `errors.As`, and prints no `Signed in`

### Requirement: What signin-outcome stores
The capability SHALL store nothing: the outcome of a check is shown and returned, and is written to no table, file
or log. What a successful check keeps is kept by the adapter inside the checked work, through `adapter.Credentials`.

#### Scenario: Pipeline: A failed check keeps nothing
- **GIVEN** the native engine's sign-in with credentials in memory, and a provider that answers 500
- **WHEN** the owner types a key
- **THEN** the sign-in fails with the provider's error, and the credentials keep nothing

### Requirement: The configuration of signin-outcome
The capability SHALL read no variable of its own. The one bound of a check is the engine's `DUQ_ENGINE_TIMEOUT`
(`engine-native`), applied by the adapter inside the checked work; the screen SHALL add no time limit and no delay to it.

#### Scenario: Pipeline: A check that outlasts the engine's time limit fails as the timeout
- **GIVEN** the native engine's sign-in with a time limit of one second on the fake clock, and a provider that never
  answers
- **WHEN** the owner types a key and the second passes
- **THEN** the sign-in fails with an error that is `engine.ErrTimeout` to `errors.Is`

### Requirement: The libraries of signin-outcome
The styled screen SHALL show the check with the spinner of `charm.land/bubbles/v2` in a program of
`charm.land/bubbletea/v2`, styled by `charm.land/lipgloss/v2`, as the installer's steps are. No spinner, no cursor
movement and no timer SHALL be written by hand; the plain screen SHALL use `fmt` alone.

#### Scenario: Pipeline: The Charm stack is used by the screen only
- **WHEN** a file outside `internal/install/screen` imports `charm.land/bubbletea/v2`
- **THEN** the linter fails the pipeline
