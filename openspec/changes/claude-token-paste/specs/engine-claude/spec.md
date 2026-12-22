## ADDED Requirements

### Requirement: The Claude token is read whole
The Claude adapter SHALL remove every white-space character from the answer to `Token the Claude CLI printed above`,
inner line breaks included, before it does anything else with it.

#### Scenario: A token copied as two rows is accepted
- **GIVEN** the install command in a terminal of 80 columns with the engine `claude` signed out, after the CLI's
  sign-in has printed the token over two rows
- **WHEN** the owner selects both rows with the mouse and pastes them into Duq's field
  `Token the Claude CLI printed above`
- **THEN** the field shows the two rows joined by a space, the command ends with `Duq is installed.`, the file
  `credential` of the volume `engine-data` holds the token without a white-space character, and the owner's next
  message is answered

#### Scenario: Pipeline: A token pasted as two rows in bracketed paste is kept whole
- **GIVEN** the styled sign-in field and a CLI that accepts the token
- **WHEN** the two rows of the token are pasted in bracketed paste with a line break between them, then Enter
- **THEN** the one step of the CLI is given the whole token and the token is kept whole

### Requirement: The Claude token's form is checked before the CLI is asked
The Claude adapter SHALL refuse an answer that does not start with `sk-ant-oat01-` with
`the token does not start with sk-ant-oat01-`, and one shorter than 80 characters with
`the token is too short; paste the whole token`, before the CLI is asked. A refused answer SHALL keep nothing and
SHALL be asked again (`signin-retry`).

#### Scenario: A cut token is refused before the CLI is asked
- **GIVEN** the install command with the engine `claude` signed out, after the CLI's sign-in
- **WHEN** the owner pastes the first 60 characters of the token into Duq's field
- **THEN** the terminal shows `✗ the token is too short; paste the whole token` at once, without
  `Checking the answer`, and the field again; the volume `engine-data` holds no file `credential`

#### Scenario: A token row as wide as the terminal is refused by the CLI and asked again
- **GIVEN** the install command in a terminal of 80 columns with the engine `claude` signed out, after the CLI's
  sign-in has printed the token over two rows
- **WHEN** the owner pastes only the first row, 80 characters, into Duq's field
- **THEN** the terminal shows `✗ the Claude CLI refused the token` and the field again, the volume `engine-data`
  holds no file `credential`, and the command goes on once the whole token is pasted

#### Scenario: An answer that is not a subscription token is refused before the CLI is asked
- **GIVEN** the install command with the engine `claude` signed out, after the CLI's sign-in
- **WHEN** the owner pastes the code of the sign-in page instead of the token into Duq's field
- **THEN** the terminal shows `✗ the token does not start with sk-ant-oat01-` at once, without
  `Checking the answer`, and the field again; the volume `engine-data` holds no file `credential`

#### Scenario: Pipeline: A token pasted as two rows without bracketed paste is never kept cut
- **GIVEN** the styled sign-in field and a CLI that refuses a token that is not whole and accepts the whole one
- **WHEN** the rows of the token are typed with Enter after each, on a terminal narrower than 80 columns and on one
  of 80 columns, then the whole token is pasted
- **THEN** a first row shorter than 80 characters and every second row are refused by the rule without a step of the
  CLI, a first row of 80 characters is refused by the CLI's step, and only the whole token is kept

#### Scenario: Pipeline: The answer's white space is removed and its form checked
- **GIVEN** the Claude adapter's attempt and a CLI that accepts the token
- **WHEN** it is answered with the token broken by a space and a line break, with a token shorter than 80 characters,
  and with an answer that does not start with `sk-ant-oat01-`
- **THEN** the first is kept without its white space after one step of the CLI, and the other two end with the
  refusals `the token is too short; paste the whole token` and `the token does not start with sk-ant-oat01-`
  without a step of the CLI
