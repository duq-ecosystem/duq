## MODIFIED Requirements

### Requirement: The subscription token is the sign-in of the Claude engine
`duq login` with the engine `claude` SHALL run `claude setup-token` on a pseudo-terminal of the owner's terminal's size,
SHALL take the token off the CLI's screen while the CLI runs, the last whole token it shows, and SHALL keep in the database a token its check
accepted. The engine SHALL be signed in while a token is kept. A step the CLI refuses for its token SHALL fail with the
signed-out error and SHALL remove the token.

#### Scenario: Login keeps the subscription token
- **GIVEN** the engine `claude` without a token
- **WHEN** the install command runs on a terminal, the owner opens the link the CLI shows on its own screen and enters
  the code of the page into the CLI's own field
- **THEN** the command ends with `Duq is installed.` without another question, and `duq login --status` exits with 0
- **AND** the table `credentials` holds the token for the engine `claude`, and the owner's next message is answered

#### Scenario: Refused token signs the engine out
- **GIVEN** a running core with the engine `claude` and a kept token that the CLI refuses
- **WHEN** the owner sends `hello`
- **THEN** the answer is `Turn failed: the engine is signed out; run the install command on the server again.`
- **AND** `duq login --status` exits with 1, and the table `credentials` holds nothing for the engine `claude`

#### Scenario: Login on a narrow terminal keeps the whole token
- **GIVEN** the engine `claude` without a token and a terminal narrower than the token
- **WHEN** the install command runs there and the owner completes the CLI's sign-in
- **THEN** the command ends with `Duq is installed.`, and the owner's next message is answered

#### Scenario: Pipeline: The token is read off the screen the CLI leaves
- **GIVEN** a screen 40 columns wide on which the CLI drew an earlier frame and then the token broken into rows
- **WHEN** the adapter reads the token off it
- **THEN** it takes the whole token, and from a screen without a token it takes none

#### Scenario: Pipeline: A token broken inside its prefix is read whole
- **GIVEN** a screen 40 columns wide on which the CLI's text wraps the token inside `sk-ant-oat01-`
- **WHEN** the adapter reads the token off it
- **THEN** it takes the whole token

#### Scenario: Pipeline: A token the CLI clears before it exits is kept
- **GIVEN** the CLI's output in chunks: a frame with the token, then a chunk that clears the screen
- **WHEN** the sign-in passes them through
- **THEN** the token taken is the one the first frame showed

## ADDED Requirements

### Requirement: The Claude sign-in shows no token
The owner's input SHALL reach the CLI unchanged. The CLI's output SHALL reach the owner's terminal until the beginning
of a token, `sk-ant-`, appears on the CLI's screen, even broken across rows, and from then on only its control
sequences, none of its text.

#### Scenario: The sign-in shows no token
- **GIVEN** the engine `claude` without a token
- **WHEN** the install command runs on a terminal and the owner completes the CLI's sign-in
- **THEN** the command ends with `Duq is installed.`, and the terminal's screen and scrollback hold no `sk-ant-`

#### Scenario: Pipeline: The output stops reaching the terminal at the token
- **GIVEN** the CLI's output in chunks: a frame with a link, then a chunk that draws the token, then a chunk of text
  and control sequences
- **WHEN** the sign-in passes them to the owner's terminal
- **THEN** the terminal receives the first chunk whole and of the rest only the control sequences, and the token is
  taken off the screen
