## ADDED Requirements

### Requirement: A refused answer of a sign-in is shown under its field, which stays

When the provider refuses the key of `native`, the Claude CLI refuses the token of `claude`, or the answer has not
the token's form, `duq login` SHALL show the refusal under the field, which stays with the answer, with no limit on
answers or time and without running a runtime's own sign-in again; without a terminal it SHALL print the refusal as
a line and the prompt again. A code a runtime's own sign-in refuses SHALL be the runtime's to show.

#### Scenario: Pipeline: A refused key is shown once and the next one is accepted
- **GIVEN** the native engine's sign-in, and a provider that refuses the first key and accepts the second
- **WHEN** the question is answered with both keys
- **THEN** the dialogue was shown `the provider refused this key` once, and the sign-in ends without an error

#### Scenario: Pipeline: A failure that is not a refusal ends the sign-in
- **GIVEN** the native engine's sign-in and a provider that answers 500
- **WHEN** the question is answered with a key
- **THEN** the sign-in ends with the provider's error after one answer, showing no refusal

### Requirement: The refusal of a sign-in's check

`adapter.RefusalError` SHALL wrap the error of a refused check of a key or a token and have its text; the native
adapter SHALL return it for the status 401 of `GET <URL>/models`, with `the provider refused this key`.
`Secret.Login` SHALL give the text of a `RefusalError`, and of an answer without the form of a secret, to the
dialogue's question as the refusal of the answer; every other failure SHALL end the question as it is.

#### Scenario: Pipeline: A key the provider refuses is a refusal and an unreachable provider is not
- **GIVEN** the native engine's sign-in, with a provider that answers 401, and with a transport that fails
- **WHEN** the owner types a key in each
- **THEN** the dialogue of the first is shown the refusal `the provider refused this key`, and the second ends with
  the transport's error, with no refusal shown


### Requirement: signin-retry is built of the question of the screens

The capability SHALL be built of `adapter.RefusalError` and `adapter.Secret` (`internal/engine/adapter`), whose
`Login` asks one question of the port `adapter.Dialogue`, and of the one question of the installer's screens,
`Ask` (`internal/install/screen`). An adapter SHALL hold no loop, and no package SHALL hold one beside the
screen's question: the styled screen asks again by the validation of its field, the plain one by the loop of its
`Ask`.

#### Scenario: Pipeline: The question of a secret keeps only a secret its check accepts
- **GIVEN** a sign-in by a secret, with a form that changes the answer or refuses it, and a check that accepts,
  refuses or fails
- **WHEN** its question is answered once in each case
- **THEN** an accepted secret is kept as its form returned it; an answer its form or its check refuses is the
  question's refusal with the text of the refusal, and keeps nothing; a failed check ends the question with its
  error

### Requirement: A refusal is shown by the library of the field

A refused answer SHALL be shown by the validation of a field of `charm.land/huh/v2`: the field's own error under
it. No retry library and no backoff SHALL be used: the next answer is checked when the owner submits it, not after
a time.

#### Scenario: Pipeline: The sign-in of an engine imports no retry library
- **WHEN** a file of `internal/provision`, of `internal/engine/adapter` or of `internal/install/screen` imports
  `github.com/cenkalti/backoff/v5`
- **THEN** the linter fails the pipeline

## MODIFIED Requirements

### Requirement: What signin-retry stores

The capability SHALL store nothing: no count of answers, no refused key and no time of an answer is kept in a
table, a file, the log or the process beyond the question. A refused key SHALL stay in the field of the terminal it
was typed into, and nowhere else, until the owner replaces it or the question ends.

#### Scenario: Pipeline: A refused key is not kept
- **GIVEN** the native engine's sign-in with credentials in memory, and a provider that refuses the first key and
  accepts the second
- **WHEN** the question is answered with both keys
- **THEN** the credentials were saved once, with the second key

### Requirement: The configuration of signin-retry

The capability SHALL read no variable: there is no limit of answers and no pause between them to configure, and
none SHALL be written as a constant.

#### Scenario: Pipeline: Ten refused keys are asked ten times
- **GIVEN** the native engine's sign-in and a provider that refuses ten keys and accepts the eleventh
- **WHEN** the question is answered with the eleven keys on the fake clock
- **THEN** the eleventh answer ends it, the dialogue was shown ten refusals, and no time has passed

## REMOVED Requirements

### Requirement: A refused attempt is shown and a new one starts

**Reason**: The installer had two mechanisms that ask until an answer is accepted, with two drawings: a refused
credential under its field, a refused sign-in as `✗ <refusal>` above a new field. The tech lead's decision of
2026-12-22, by the owner's measure: one mechanism and one drawing.
**Migration**: `A refused answer of a sign-in is shown under its field, which stays`.

### Requirement: The refusal of a sign-in attempt

**Reason**: A sign-in has no attempts: one question is asked until its answer is accepted.
**Migration**: `The refusal of a sign-in's check`.

### Requirement: The loop of attempts and the screen's refusal

**Reason**: The loop of `provision.SignIn` and the method `Refused` of the sign-in screens are deleted: the screen's
question is the one mechanism that asks again.
**Migration**: `install`, `The port Screen of the installer asks and steps` and
`The use cases of internal/provision`.

### Requirement: signin-retry is built of these packages

**Reason**: Its scenario names the loop of attempts, which is deleted.
**Migration**: `signin-retry is built of the question of the screens`.

### Requirement: The libraries of signin-retry

**Reason**: It states the library of the loop of attempts, which is deleted.
**Migration**: `A refusal is shown by the library of the field`.
