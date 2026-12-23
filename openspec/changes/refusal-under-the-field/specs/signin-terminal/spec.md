## MODIFIED Requirements

### Requirement: The engine is signed in on the installer's terminal

`duq login` SHALL run the sign-in of the configured engine on its terminal: the runtime's own sign-in on its own
screen for `antigravity` and `claude`, then Duq's question of the token for `claude` and of the key for `native`. A
refused key or token SHALL be shown under the field, which stays (`signin-retry`); any other failure SHALL end it
with the status 1 and `duq: <error>`; Ctrl-C, with 130 and `duq: interrupted`. The core SHALL NOT sign its engine
in.

#### Scenario: A refused key ends the install command
- **GIVEN** the install command on a terminal with the engine `native` signed out
- **WHEN** the owner types a key the provider refuses into the field `API key of the model provider`
- **THEN** the terminal shows `the provider refused this key` under the field, which stays with the key, and the
  install command goes on once the key is replaced by one the provider accepts

### Requirement: The sign-in asks in Duq's field

Each value a sign-in asks for SHALL be asked in a field titled with the question that stays, with
`The answer is empty.` under it, while the answer is empty, and SHALL be given to the sign-in's check without the
spaces around it. Without a terminal the question SHALL be asked as the line `<question>: `, and an empty line SHALL
print `The answer is empty.` as a line and the question again.

#### Scenario: Pipeline: An empty answer is asked again
- **GIVEN** the styled sign-in screen and the plain one
- **WHEN** each is answered with an empty line, then with a code
- **THEN** the styled screen shows `The answer is empty.` under the field, the plain one prints it as a line, and
  the check of each is asked of the code alone

## ADDED Requirements

### Requirement: The port adapter.Dialogue asks until an answer is accepted

`adapter.Dialogue` SHALL offer `Ask`, which asks the owner a question until its check accepts the answer, given to
the check without the spaces around it and never empty, and returns the check's error or the question's; and
`Check` (`signin-outcome`). Ctrl-C at `Ask` SHALL return `install.ErrInterrupted`, which `duq login` ends on with
the status 130 and `duq: interrupted`.

#### Scenario: Pipeline: The plain dialogue gives its check the answer without its spaces
- **GIVEN** the plain sign-in screen whose input holds an empty line and then ` key `
- **WHEN** `Ask` is called with a question and a check
- **THEN** the check is asked of `key`, and never of an empty answer

## REMOVED Requirements

### Requirement: The port adapter.Dialogue

**Reason**: `Ask` returned the owner's answer, and a refused one was asked again by a loop outside the screen.
**Migration**: `The port adapter.Dialogue asks until an answer is accepted`.
