## MODIFIED Requirements

### Requirement: The Claude token is asked in Duq's field

After the CLI's sign-in has exited with 0, `duq login` with the engine `claude` SHALL ask
`Paste the token the Claude CLI printed above` in Duq's sign-in field, SHALL check the answer by one step of the CLI
with it inside the field's check, and SHALL keep a token the check accepted in the file `credential` of the engine's
directory and nowhere else. The engine SHALL be signed in while a token is kept.

#### Scenario: Login keeps the subscription token
- **GIVEN** the engine `claude` without a token
- **WHEN** the install command runs on a terminal, the owner opens the link the CLI shows on its own screen, enters
  the code of the page into the CLI's own field, and pastes the token the CLI printed into Duq's field
  `Paste the token the Claude CLI printed above`
- **THEN** the command ends with `Duq is installed.` without another question, and `duq login --status` exits with 0
- **AND** the file `credential` of the volume `engine-data` holds the token, the table `secrets` holds no row
  `engine/claude`, `.env` holds no `CLAUDE_CODE_OAUTH_TOKEN`, and the owner's next message is answered

#### Scenario: Pipeline: The token question keeps a token the CLI accepts
- **GIVEN** the engine `claude` without a token and a CLI that answers a step with the token
- **WHEN** the adapter's question is answered with the token
- **THEN** it asked `Paste the token the Claude CLI printed above`, made one step of the CLI with
  `CLAUDE_CODE_OAUTH_TOKEN` set to the token inside the question's check, and keeps the token

#### Scenario: An abandoned Claude sign-in keeps nothing
- **GIVEN** the install command on a terminal with the engine `claude` signed out
- **WHEN** the owner presses Ctrl-C at the CLI's field of the code, or at Duq's field of the token
- **THEN** the command ends with the status 130 and `duq: interrupted`, and the volume `engine-data` holds no file
  `credential`

### Requirement: A refused Claude token is asked again

A token the CLI refuses in the check (`authentication_failed`) SHALL be refused with
`the Claude CLI refused the token` under Duq's field, which stays for the next answer (`signin-retry`), keeping
nothing and without running the CLI's sign-in again. Each token SHALL be checked by a step of the CLI started for
it. Any other failure of the check SHALL end `duq login` with the status 1 and the error.

#### Scenario: A refused token is asked again
- **GIVEN** the install command on a terminal with the engine `claude` signed out, after the CLI's sign-in
- **WHEN** the owner pastes a token the CLI refuses into Duq's field
- **THEN** the terminal shows `the Claude CLI refused the token` under the field, which stays with the token, no
  screen of the CLI, and the install command goes on once the token in the field is replaced by the one the CLI
  printed

#### Scenario: Pipeline: A refused token is shown and asked again without the CLI's sign-in
- **GIVEN** the engine `claude` without a token and a CLI that refuses the first token with `authentication_failed`
  and accepts the second
- **WHEN** the adapter's question is answered with the first token, then with the second
- **THEN** the dialogue was shown the refusal `the Claude CLI refused the token`, nothing of the first token is
  kept, the second is kept, and the CLI was started for one step with each token and for no sign-in

### Requirement: The Claude token's form is checked before the CLI is asked

The Claude adapter SHALL refuse an answer that does not start with `sk-ant-oat01-` with
`the token does not start with sk-ant-oat01-`, and one shorter than 80 characters with
`the token is too short; paste the whole token`, before the CLI is asked. A refused answer SHALL keep nothing and
SHALL be shown under the field, which stays for the next answer (`signin-retry`).

#### Scenario: A cut token is refused before the CLI is asked
- **GIVEN** the install command with the engine `claude` signed out, after the CLI's sign-in
- **WHEN** the owner pastes the first 60 characters of the token into Duq's field
- **THEN** the terminal shows `the token is too short; paste the whole token` under the field at once, with no step
  of the CLI; the volume `engine-data` holds no file `credential`

#### Scenario: A token row as wide as the terminal is refused by the CLI and asked again
- **GIVEN** the install command in a terminal of 80 columns with the engine `claude` signed out, after the CLI's
  sign-in has printed the token over two rows
- **WHEN** the owner pastes only the first row, 80 characters, into Duq's field
- **THEN** the terminal shows `the Claude CLI refused the token` under the field, which stays with the row, the
  volume `engine-data` holds no file `credential`, and the command goes on once the field holds the whole token

#### Scenario: An answer that is not a subscription token is refused before the CLI is asked
- **GIVEN** the install command with the engine `claude` signed out, after the CLI's sign-in
- **WHEN** the owner pastes the code of the sign-in page instead of the token into Duq's field
- **THEN** the terminal shows `the token does not start with sk-ant-oat01-` under the field at once, with no step of
  the CLI; the volume `engine-data` holds no file `credential`

#### Scenario: Pipeline: A token pasted as two rows without bracketed paste is never kept cut
- **GIVEN** the styled sign-in field and a check that accepts the whole token alone, on a terminal narrower than 80
  columns and on one of 80 columns; and the Claude adapter's question with a CLI that refuses a token that is not
  whole and accepts the whole one
- **WHEN** the first row of the token is typed with Enter, then the second row with Enter; and the adapter's
  question is answered with the first row, the second row and the whole token
- **THEN** the field's check is asked of the first row, which it refuses under the field that stays, and then of
  the whole token, the second row typed after the first; the adapter refuses a first row shorter than 80 characters
  and every second row by the rule without a step of the CLI, a first row of 80 characters by the CLI's step, and
  keeps only the whole token

#### Scenario: Pipeline: The answer's white space is removed and its form checked
- **GIVEN** the Claude adapter's question and a CLI that accepts the token
- **WHEN** it is answered with the token broken by a space and a line break, with a token shorter than 80 characters,
  and with an answer that does not start with `sk-ant-oat01-`
- **THEN** the first is kept without its white space after one step of the CLI, and the other two are refused with
  `the token is too short; paste the whole token` and `the token does not start with sk-ant-oat01-`
