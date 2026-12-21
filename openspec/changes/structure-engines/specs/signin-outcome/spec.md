## ADDED Requirements

### Requirement: signin-outcome is built of these packages
The capability SHALL be built of the method `Check` of the port `adapter.Dialogue` (`internal/engine/adapter`), its
two implementations in `internal/install/screen` (the styled screen and the plain one), and the one call of `Check`
in each adapter's `Login`. An adapter SHALL print nothing about the outcome itself, and the screen SHALL know no
engine: its texts `Checking the answer` and `Signed in` are the same for every one.

#### Scenario: Pipeline: The screen of a sign-in imports no engine adapter
- **WHEN** a file of `internal/install/screen` imports `internal/engine/registry` or an engine adapter
- **THEN** the linter fails the pipeline

### Requirement: The check of a dialogue
`Check(ctx context.Context, run func(ctx context.Context) error) error` SHALL call `run` once, with a context that
ends when `ctx` ends or the owner interrupts, show that the answer is being checked while `run` runs, show the
outcome, and return `run`'s error unchanged, so that a `RefusalError` stays one to `errors.As`. It names no error of
its own but the interruption.

#### Scenario: Pipeline: The check returns the error of what it ran
- **GIVEN** the plain sign-in screen
- **WHEN** a check runs a function that returns a `RefusalError`
- **THEN** the check returns an error that is a `RefusalError` to `errors.As`, and prints no `Signed in`

### Requirement: What signin-outcome stores
The capability SHALL store nothing: the outcome of a check is shown and returned, and is written to no table, file
or log. What a successful check keeps is kept by the adapter inside `run`, through `adapter.Credentials`.

#### Scenario: Pipeline: A failed check keeps nothing
- **GIVEN** the native engine's sign-in with credentials in memory, and a provider that answers 500
- **WHEN** the owner types a key
- **THEN** the sign-in fails with the provider's error, and the credentials keep nothing

### Requirement: The configuration of signin-outcome
The capability SHALL read no variable of its own. The one bound of a check is the engine's `DUQ_ENGINE_TIMEOUT`
(`engine-native`), applied by the adapter inside `run`; the screen SHALL add no time limit and no delay to it.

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

### Requirement: The budget of signin-outcome
The capability SHALL add no package and no file. Its working code is `Check` of the two screens, at most 45 lines,
counted in the budget of `internal/install/screen` (`install`), and the calls of `Check` in the three adapters,
counted in theirs. Its tests SHALL be at most 45 lines, in `internal/install/screen` and
`internal/engine/native`.

#### Scenario: A pull request to the check of a sign-in states its lines
- **WHEN** a pull request changes `Check` of a sign-in screen
- **THEN** its description gives the lines of working code of `internal/install/screen` before and after, and the
  lead merges it only when they are not above that package's number
