# signin-retry Specification

## Purpose

TBD - created by archiving change signin-retry. Update Purpose after archive.

## Requirements

### Requirement: A refused attempt is shown and a new one starts
When the runtime or the provider refuses the code or the key of a sign-in attempt, `duq login` SHALL show the refusal's
text on a line of its own, after a cross on a terminal, and SHALL start a new attempt through the same screen: the
question again, and for an engine with a link a new link, the refused code being spent. The number of attempts SHALL
have no limit; each attempt SHALL have the sign-in's two time limits. Ctrl-C SHALL end it with `duq: interrupted`.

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

#### Scenario: Pipeline: A refused code is a refusal
- **GIVEN** the recorded screens of the Claude CLI and of the Antigravity CLI that refuse a code
- **WHEN** each adapter reads its outcome
- **THEN** the attempt ends with a refusal named with the CLI's text

#### Scenario: A refused Claude code is asked again with a new link
- **GIVEN** the install command on a terminal with the engine `claude` signed out
- **WHEN** the owner pastes a code the CLI does not accept, then opens the new link Duq shows and pastes its code
- **THEN** the terminal shows `✗ the Claude CLI refused the code: That code wasn't accepted.` and the rest of the CLI's
  text, then the new link and the field, and the command ends with `Duq is installed.`
