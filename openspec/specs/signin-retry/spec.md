# signin-retry Specification

## Purpose

TBD - created by archiving change signin-retry. Update Purpose after archive.

## Requirements

### Requirement: A refused attempt is shown and a new one starts
When the provider refuses the key of a sign-in attempt of the engine `native`, `duq login` SHALL show the refusal's
text on a line of its own, after a cross on a terminal, and SHALL start a new attempt through the same screen: the
question again. The number of attempts SHALL have no limit, and an attempt SHALL have no time limit. Ctrl-C SHALL end
it with `duq: interrupted`. A code a runtime's own sign-in refuses SHALL be the runtime's to show and to ask again on
its own screen; Duq SHALL start no attempt for it.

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
