## MODIFIED Requirements

### Requirement: The check of the answer is shown while it runs

While Duq checks a submitted key or token, its field SHALL stay with the steps' spinner under it beside
`Checking the answer`; then the refusal is shown under the field, or `✓ Signed in` takes its place. A sign-in that
asks nothing of Duq's SHALL show the spinner with `Checking the answer`, then `✓ Signed in` or
`✗ Checking the answer` and the error; without a terminal it prints `Signed in` after a success. Ctrl-C during a
check SHALL end it with `duq: interrupted`.

#### Scenario: Pipeline: The styled screen shows the check and its outcome
- **GIVEN** the styled sign-in screen
- **WHEN** a check without a question runs and succeeds, and another runs and fails
- **THEN** the screen shows `Checking the answer` while each runs, then `✓ Signed in` for the first and
  `✗ Checking the answer` for the second

#### Scenario: Pipeline: The plain screen prints the outcome
- **GIVEN** the plain sign-in screen
- **WHEN** a check without a question runs and succeeds
- **THEN** it prints `Signed in` as a line

#### Scenario: Pipeline: The native key is checked inside the dialogue's check
- **GIVEN** the native engine's sign-in
- **WHEN** the owner types a key
- **THEN** the key is checked with the provider inside the check of the dialogue's question, and kept there when it
  is accepted

#### Scenario: The terminal is not silent while the Claude token is checked
- **GIVEN** the install command on a terminal with the engine `claude` signed out
- **WHEN** the owner has entered the code of the page into the CLI, the CLI has shown its token and exited, and the
  owner has pasted the token into Duq's field and pressed Enter
- **THEN** `Checking the answer` with the turning spinner is shown under the field until `✓ Signed in` takes the
  field's place

### Requirement: signin-outcome is built of these packages

The capability SHALL be built of the port `adapter.Dialogue`: its `Ask`, whose check the screen shows while it runs,
and its `Check`, for a sign-in that asks nothing; of their one implementation in `internal/install/screen`; and of
the one call of `Ask` or `Check` in each adapter's `Login`. An adapter SHALL print nothing about the outcome, and
the screen SHALL know no engine: `Checking the answer` and `Signed in` are the same for every one.

#### Scenario: Pipeline: The screen of a sign-in imports no engine adapter
- **WHEN** a file of `internal/install/screen` imports `internal/engine/registry` or an engine adapter
- **THEN** the linter fails the pipeline

### Requirement: The check of a dialogue

`Check` of a dialogue SHALL call the work it is given once, with a context that ends when the caller's ends or the
owner interrupts, show that the sign-in is being checked while the work runs, show the outcome, and return the
work's error unchanged. It names no error of its own but the interruption. The check of a question of `Ask` SHALL
be called once for each answer submitted, with a context that ends when the caller's ends or the owner interrupts.

#### Scenario: Pipeline: The check returns the error of what it ran
- **GIVEN** the plain sign-in screen
- **WHEN** a check runs a function that returns an error
- **THEN** the check returns that error, and prints no `Signed in`
