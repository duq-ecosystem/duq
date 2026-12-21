## ADDED Requirements

### Requirement: signin-retry is built of these packages
The capability SHALL be built of `adapter.RefusalError` (`internal/engine/adapter`), the one loop of attempts
`provision.SignIn` (`internal/provision`), which `duq login` of `cmd/duq` calls, and the method `Refused` of the
sign-in screens (`internal/install/screen`). An adapter SHALL run one attempt and never loop; the loop SHALL know no
adapter and no text of a refusal.

#### Scenario: Pipeline: The loop of attempts imports no engine adapter
- **WHEN** a file of `internal/provision` imports `internal/engine/registry` or an engine adapter
- **THEN** the linter fails the pipeline

### Requirement: The refusal of a sign-in attempt
`adapter.RefusalError` SHALL be `struct{ Err error }` with `Error() string`, the text of `Err`, and `Unwrap() error`.
An adapter's `Login` SHALL return it only for an attempt whose answer the provider refused and that may be asked
again; the native adapter SHALL return it for the status 401 of `GET <URL>/models`, with the text `the provider
refused this key`. Every other failure SHALL be returned as it is.

#### Scenario: Pipeline: A key the provider refuses is a refusal and an unreachable provider is not
- **GIVEN** the native engine's sign-in, with a provider that answers 401, and with a transport that fails
- **WHEN** the owner types a key in each
- **THEN** the first fails with a `RefusalError` whose text is `the provider refused this key`, and the second with
  the transport's error, which is no `RefusalError`

### Requirement: The loop of attempts and the screen's refusal
`provision.SignIn(ctx context.Context, s install.SignIn, login func(context.Context, adapter.Dialogue) error) error`
SHALL call `login` until its error is no `RefusalError`, and after each refusal SHALL call `Refused(ctx
context.Context, text string) error` of the screen with the refusal's text. It SHALL count no attempt and wait for
nothing between two.

#### Scenario: Pipeline: The loop ends when the screen cannot show the refusal
- **GIVEN** a sign-in whose attempt is refused, and a screen whose `Refused` returns an error
- **WHEN** the loop runs
- **THEN** it ends with the screen's error after one attempt

### Requirement: What signin-retry stores
The capability SHALL store nothing: no count of attempts, no refused key and no time of an attempt is kept in a
table, a file, the log or the process beyond the attempt. A refused key SHALL be dropped when its attempt ends.

#### Scenario: Pipeline: A refused key is not kept
- **GIVEN** the native engine's sign-in with credentials in memory, and a provider that refuses the first key and
  accepts the second
- **WHEN** the loop runs and both keys are typed
- **THEN** the credentials were saved once, with the second key

### Requirement: The configuration of signin-retry
The capability SHALL read no variable: there is no limit of attempts and no pause between them to configure, and
none SHALL be written as a constant.

#### Scenario: Pipeline: Ten refused keys are asked ten times
- **GIVEN** a sign-in whose first ten attempts are refused
- **WHEN** the loop runs on the fake clock
- **THEN** the eleventh attempt ends it, the screen was shown ten refusals, and no time has passed

### Requirement: The libraries of signin-retry
The loop SHALL use the standard library alone, `errors.As` for the refusal. No retry library and no backoff SHALL be
used: the next attempt starts when the owner answers, not after a time.

#### Scenario: Pipeline: The loop of attempts uses no library
- **WHEN** a file of `internal/provision` imports `github.com/cenkalti/backoff/v5`
- **THEN** the linter fails the pipeline

### Requirement: The budget of signin-retry
The capability SHALL add no package. Its working code SHALL be at most: `adapter.RefusalError` 5 lines, counted in
`internal/engine/adapter` (`engine-native`); `provision.SignIn` 12 lines and `Refused` of the two screens 15 lines,
counted in `internal/provision` and `internal/install/screen` (`install`). Its tests SHALL be at most 30 lines.

#### Scenario: A pull request to the loop of attempts states its lines
- **WHEN** a pull request changes `provision.SignIn` or `Refused` of a sign-in screen
- **THEN** its description gives the lines of working code of the package before and after, and the lead merges it
  only when they are not above that package's number
