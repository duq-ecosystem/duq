## ADDED Requirements

### Requirement: The Claude sign-in tells its steps before the CLI's screen
The Claude adapter SHALL declare the steps of its runtime's sign-in, which `duq login` shows before
`claude setup-token` starts (`signin-native-screens`):

1. `The Claude CLI shows a link. Open it in a browser and sign in.`
2. `Paste the code the browser shows into the CLI.`
3. `The CLI prints a token that starts with sk-ant-oat01-.`
4. `Select the whole token, every row of it, and copy it.`
5. `Duq asks for the token right after. Paste it there.`

#### Scenario: The owner is told the steps of the Claude sign-in before the CLI's screen
- **GIVEN** the install command run over SSH on a terminal, with the engine `claude` signed out
- **WHEN** the sign-in step comes
- **THEN** the terminal shows `The steps of this sign-in:` and the five steps of the Claude adapter, numbered, a row
  each, then an empty row, then the Claude CLI's own screen; an owner who does what the steps say ends with
  `Duq is installed.`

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
- **WHEN** the adapter's attempt is answered with the token
- **THEN** it asked `Paste the token the Claude CLI printed above`, made one step of the CLI with
  `CLAUDE_CODE_OAUTH_TOKEN` set to the token inside the dialogue's check, and keeps the token

#### Scenario: An abandoned Claude sign-in keeps nothing
- **GIVEN** the install command on a terminal with the engine `claude` signed out
- **WHEN** the owner presses Ctrl-C at the CLI's field of the code, or at Duq's field of the token
- **THEN** the command ends with the status 130 and `duq: interrupted`, and the volume `engine-data` holds no file
  `credential`

### Requirement: The Claude token is read whole
The Claude adapter SHALL remove every white-space character from the answer to
`Paste the token the Claude CLI printed above`, inner line breaks included, before it does anything else with it.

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
