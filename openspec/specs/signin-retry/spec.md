# signin-retry Specification

## Purpose

A key the model provider refuses is shown and asked again on the spot, without ending the installer.

## Requirements

### Requirement: A refused attempt is shown and a new one starts
When the provider refuses the key of an attempt of the engine `native`, or the Claude CLI refuses the token of an
attempt of the engine `claude`, `duq login` SHALL show the refusal's text on a line of its own and SHALL ask again
through the same screen, with no limit on attempts or time, without running a runtime's own sign-in again. Ctrl-C
SHALL end it with `duq: interrupted`. A code a runtime's own sign-in refuses SHALL be the runtime's to show and ask
again on its screen.

#### Scenario: Pipeline: A refused attempt is shown and a new one starts
- **GIVEN** a sign-in whose first two attempts are refused with `the provider refused this key`
- **WHEN** `duq login` runs it
- **THEN** the screen is shown the refusal twice and the third attempt ends the sign-in

#### Scenario: Pipeline: A failure that is not a refusal ends the sign-in
- **GIVEN** a sign-in whose attempt fails without a refusal
- **WHEN** `duq login` runs it
- **THEN** it ends with that failure after one attempt, showing no refusal

#### Scenario: Pipeline: The refusal is shown above the next question
- **GIVEN** the styled sign-in screen and the plain one
- **WHEN** each is shown the refusal `the provider refused this key` and then asks the question
- **THEN** the styled screen shows `✗ the provider refused this key` on a row of its own above the question, and the
  plain one prints `the provider refused this key` as a line

### Requirement: signin-retry is built of these packages
The capability SHALL be built of `adapter.RefusalError` (`internal/engine/adapter`), the one loop of attempts
`provision.SignIn` (`internal/provision`), which `duq login` of `cmd/duq` calls, and the method `Refused` of the
sign-in screens (`internal/install/screen`). An adapter SHALL run one attempt and never loop; the loop SHALL know no
adapter and no text of a refusal.

#### Scenario: Pipeline: The loop of attempts imports no engine adapter
- **WHEN** a file of `internal/provision` imports `internal/engine/registry` or an engine adapter
- **THEN** the linter fails the pipeline

### Requirement: The refusal of a sign-in attempt
`adapter.RefusalError` SHALL wrap the error of a refused attempt and have its text. An adapter's `Login` SHALL return it only for an attempt whose answer the provider refused and that may be asked
again; the native adapter SHALL return it for the status 401 of `GET <URL>/models`, with the text `the provider
refused this key`. Every other failure SHALL be returned as it is.

#### Scenario: Pipeline: A key the provider refuses is a refusal and an unreachable provider is not
- **GIVEN** the native engine's sign-in, with a provider that answers 401, and with a transport that fails
- **WHEN** the owner types a key in each
- **THEN** the first fails with a `RefusalError` whose text is `the provider refused this key`, and the second with
  the transport's error, which is no `RefusalError`

### Requirement: The loop of attempts and the screen's refusal
`provision.SignIn` SHALL call the adapter's sign-in until its error is no `RefusalError`, and after each refusal
SHALL call `Refused` of the screen with the refusal's text. It SHALL count no attempt and wait for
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
