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
- **WHEN** the adapter's question is answered with the first token, a part of a token or the code of the page, then
  with the second
- **THEN** the dialogue was shown the refusal `the Claude CLI refused the token`, nothing of the first token is
  kept, the second is kept, and the CLI was started for one step with each token and for no sign-in

### Requirement: The Claude token is read whole

The Claude adapter SHALL remove every white-space character from the answer to
`Paste the token the Claude CLI printed above`, inner line breaks included, before it does anything else with it, and
SHALL judge nothing else of it: whether it is a token is the CLI's answer.

#### Scenario: A token copied as two rows is accepted
- **GIVEN** the install command in a terminal of 80 columns with the engine `claude` signed out, after the CLI's
  sign-in has printed the token over two rows
- **WHEN** the owner selects both rows with the mouse and pastes them into Duq's field
  `Paste the token the Claude CLI printed above`
- **THEN** the field shows the two rows joined by a space, the command ends with `Duq is installed.`, the file
  `credential` of the volume `engine-data` holds the token without a white-space character, and the owner's next
  message is answered

#### Scenario: Pipeline: A token pasted as two rows in bracketed paste is kept whole
- **GIVEN** the styled sign-in field and a CLI that accepts the token
- **WHEN** the two rows of the token are pasted in bracketed paste with a line break between them, then Enter
- **THEN** the one step of the CLI is given the whole token and the token is kept whole

#### Scenario: Pipeline: The answer's white space is removed
- **GIVEN** the Claude adapter's question and a CLI that accepts the token
- **WHEN** it is answered with the token broken by spaces and a line break
- **THEN** the one step of the CLI is given the token without white space, and that token is kept

## REMOVED Requirements

### Requirement: The Claude token's form is checked before the CLI is asked
**Reason**: the owner's word: a wrong token gets the one error that it is refused, and nothing more is asked of it. The
CLI refuses a cut token and the code of the page itself.
**Migration**: none.
