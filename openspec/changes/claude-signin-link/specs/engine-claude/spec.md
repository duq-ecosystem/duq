## MODIFIED Requirements

### Requirement: The subscription token is the sign-in of the Claude engine
`duq login` with the engine `claude` SHALL run `claude setup-token` on a pseudo-terminal the owner does not see,
SHALL give it the code the owner enters on Duq's screen, SHALL take the token the CLI then shows, and SHALL keep in the
database a token that its check accepted. It SHALL ask the owner nothing but the code. The engine SHALL be signed in
while a token is kept. A step the CLI refuses for its token SHALL fail with the signed-out error and SHALL remove it.

#### Scenario: Login keeps the subscription token
- **GIVEN** the engine `claude` without a token
- **WHEN** the install command runs on a terminal and the owner opens the link the installer shows and pastes the
  code of the page into the installer's field
- **THEN** the command ends with `Duq is installed.` without another question, and `duq login --status` exits with 0
- **AND** the table `credentials` holds the token for the engine `claude`, and the owner's next message is answered

#### Scenario: Refused token signs the engine out
- **GIVEN** a running core with the engine `claude` and a kept token that the CLI refuses
- **WHEN** the owner sends `hello`
- **THEN** the answer is `Turn failed: the engine is signed out; run the install command on the server again.`
- **AND** `duq login --status` exits with 1, and the table `credentials` holds nothing for the engine `claude`

#### Scenario: Login on a narrow terminal keeps the whole token
- **GIVEN** the engine `claude` without a token and a terminal narrower than the token
- **WHEN** the install command runs there and the owner completes the sign-in
- **THEN** the command ends with `Duq is installed.`, and the owner's next message is answered

### Requirement: The Claude sign-in checks the token
`duq login` with the engine `claude` SHALL check the token it took by one step of the adapter with it before it keeps
it. When its input is not a terminal, the CLI shows no link, the CLI refuses the code, the CLI shows no token, the CLI
refuses the token (`authentication_failed`), or the step fails, `duq login` SHALL exit with a non-zero status and the
error, keeping nothing. A refused code SHALL be named `the Claude CLI refused the code: <text>`, with the text the CLI
gives for it.

#### Scenario: Refused token is asked again at sign-in
- **GIVEN** the engine `claude` without a token
- **WHEN** `duq login` runs and the token the CLI showed is one the CLI refuses
- **THEN** it exits with a non-zero status, and the table `credentials` holds no token for the engine `claude`

#### Scenario: Sign-in without a terminal fails at once
- **GIVEN** the engine `claude` without a token
- **WHEN** `duq login` runs with an input that is not a terminal
- **THEN** it exits with a non-zero status and `the Claude sign-in needs a terminal`, without starting the CLI

#### Scenario: A refused code ends the sign-in with the CLI's text
- **GIVEN** the engine `claude` without a token
- **WHEN** `duq login` runs on a terminal and the owner pastes a code the CLI does not accept
- **THEN** it exits with a non-zero status and `the Claude CLI refused the code: That code wasn't accepted.` followed
  by the rest of the CLI's text, and the table `credentials` holds no token for the engine `claude`

## ADDED Requirements

### Requirement: The Claude sign-in link is drawn by Duq
On a terminal, `duq login` with the engine `claude` SHALL show `Open this link to sign in to Claude:`, the whole
link of the CLI on a line of its own as one terminal hyperlink whose target and text are the link, the dim hint line of
the pairing, and a QR code of the link by the rule of the pairing's QR code. Nothing the CLI draws SHALL reach the
terminal, and the installer SHALL NOT print the hint line above this sign-in.

#### Scenario: Pipeline: The styled sign-in shows the link, the hint and the code field
- **GIVEN** the styled sign-in screen on a terminal of 100 × 30
- **WHEN** it shows a link and asks for the code
- **THEN** the output holds one hyperlink whose target and text are the link, and the screen shows the prompt, the
  link, the hint and the question on rows of their own in that order, and the typed code is returned

#### Scenario: Pipeline: The link is the CLI's whole hyperlink target
- **GIVEN** the bytes the Claude CLI 2.1.351 writes on a terminal narrower than its link
- **WHEN** the adapter reads the link from them
- **THEN** the link is the whole target of the CLI's hyperlink, not the part on the first row

#### Scenario: The owner opens the Claude sign-in link from the installer
- **GIVEN** the install command run over SSH from the owner's terminal, with the engine `claude` signed out
- **WHEN** the sign-in step comes
- **THEN** the terminal shows Duq's lines and field and none of the CLI's screen, and opening the link (click,
  Ctrl+click or right-click) opens the claude.ai authorization page; the code it gives, pasted into the field, ends
  the install with `Duq is installed.`

#### Scenario: The owner copies the Claude sign-in link on a narrow terminal
- **GIVEN** the install command run over SSH from the owner's terminal narrower than the link, with the engine
  `claude` signed out
- **WHEN** the owner selects the link with the mouse, copies it and pastes it into the browser
- **THEN** the pasted text is the whole link on one line, and the browser opens the claude.ai authorization page

### Requirement: The Claude sign-in asks for the code in Duq's field
Under the link, `duq login` with the engine `claude` SHALL ask `Paste the code from the page` in a field of its own,
and SHALL keep the field with `The code is empty.` under it for an empty answer. After the code it SHALL show the duck
beside `Signing in to Claude`, then `✓ Signed in to Claude`. Without a terminal on its output it SHALL print
`Open this link to sign in to Claude: <link>` and ask `Paste the code from the page: ` as lines.

#### Scenario: Pipeline: An empty code is asked again
- **GIVEN** the styled sign-in screen and the plain one
- **WHEN** each is answered with an empty line, then with a code
- **THEN** the styled screen shows `The code is empty.` under the field and each returns the code

### Requirement: Ctrl-C ends the Claude sign-in
Ctrl-C in the field of the code or during the wait of the Claude sign-in SHALL end `duq login` with the exit status 130
and SHALL stop the CLI.

#### Scenario: Ctrl-C in the code field ends the sign-in
- **GIVEN** the install command on a terminal with the engine `claude` signed out
- **WHEN** the owner presses Ctrl-C in the field `Paste the code from the page`
- **THEN** the installer ends as interrupted, no process of the CLI is left in the core's container, and the table
  `credentials` holds no token for the engine `claude`
