## MODIFIED Requirements

### Requirement: The check of the answer is shown while it runs
After the owner submits the key of the native sign-in, and after the own sign-in of the Claude CLI or the Antigravity
CLI has ended on the owner's terminal, the sign-in screen SHALL show the spinner of the installer's steps with
`Checking the answer` while Duq checks the outcome: the key with the provider, the Claude token by one step of the CLI,
the Antigravity sign-in by `agy login --status`. It SHALL then show `✓ Signed in` after a success, or
`✗ Checking the answer` followed by the refusal or the error. Without a terminal, `Signed in` SHALL be printed as a line
after a success. Ctrl-C during the check SHALL end it with `duq: interrupted`.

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

## REMOVED Requirements

### Requirement: The Claude CLI is given the code so that it submits it
**Reason**: Duq no longer types the code: the owner types it into the CLI's own field, as any key of a person arrives.
**Migration**: `A runtime's own sign-in runs on its own screen` of `signin-native-screens`.

### Requirement: A Claude sign-in whose limit passes names what the CLI showed
**Reason**: The Claude sign-in has no time limit any more, and the owner sees the CLI's screen.
**Migration**: None.
