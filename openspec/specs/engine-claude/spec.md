# engine-claude Specification

## Purpose

The engine adapter `claude`: Duq runs on Claude by the owner's subscription, through the Claude Code CLI kept as one
child process, with the subscription token as its sign-in.

## Requirements

### Requirement: The Claude engine runs the Claude Code CLI
The engine adapter `claude` SHALL run the Claude Code CLI as one child process that it keeps between steps, with the
system text of the request in place of the CLI's own and with no tools. It SHALL keep the contract of every engine
adapter.

#### Scenario: Core answers through the Claude engine
- **GIVEN** a running core with the engine `claude` and a signed-in runtime
- **WHEN** the owner sends `hello`
- **THEN** the owner receives the model's answer
- **AND** the data of `model.replied` holds as input tokens the sum of the input tokens, the tokens written to the
  cache and the tokens read from it that the CLI reported, as output tokens the output tokens it reported, and a
  session that is not empty

#### Scenario: Claude engine keeps its process between steps
- **GIVEN** a running core with the engine `claude`
- **WHEN** the owner sends two messages, one after the other's answer
- **THEN** both steps are made by the same CLI process

### Requirement: The Claude engine is paid by the subscription
The adapter SHALL give the CLI the subscription token of the sign-in and SHALL NOT let `ANTHROPIC_API_KEY` or
`ANTHROPIC_AUTH_TOKEN` of the core's environment reach it: with one of them the CLI bills the API instead.

#### Scenario: API key of the environment does not reach the CLI
- **GIVEN** a running core with the engine `claude` and `ANTHROPIC_API_KEY` in its environment
- **WHEN** the owner sends a message
- **THEN** the environment of the CLI process holds `CLAUDE_CODE_OAUTH_TOKEN` and neither `ANTHROPIC_API_KEY` nor
  `ANTHROPIC_AUTH_TOKEN`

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

### Requirement: The Claude engine names the failures of the CLI
A usage limit of the subscription SHALL fail the step with `the Claude subscription's usage limit is reached.`, and
any other error the CLI reports with `the Claude CLI failed: <text>`.

#### Scenario: Usage limit of the subscription is named
- **GIVEN** a running core with the engine `claude` whose subscription has reached its usage limit
- **WHEN** the owner sends a message
- **THEN** the answer is `Turn failed: the Claude subscription's usage limit is reached.`

#### Scenario: Error of the CLI is shown with its text
- **GIVEN** a running core with the engine `claude`
- **WHEN** the owner sends a message and the CLI reports an error with the text T for its step
- **THEN** the answer is `Turn failed: the Claude CLI failed: T`

### Requirement: Production keeps its engine after the Claude engine
The deployment of this change SHALL leave the production server on the engine it runs.

#### Scenario: Pipeline: production answers on its engine after the Claude engine
- **WHEN** the commit of this change is deployed by the pipeline
- **THEN** the `.env` of the production server holds the same `DUQ_ENGINE` as before and no `DUQ_ENGINE_MODEL`
- **AND** the owner sends a message and gets an answer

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

### Requirement: Only an exit of the Claude CLI that the adapter did not ask for is logged
The adapter SHALL write one log record with `"msg":"engine exited"` and the field `status` when a process of the CLI
exits without the adapter having asked it to end. An exit the adapter asked for SHALL write no record: the end of the
process when the engine is closed, after the check of `duq login`, and when the adapter kills the process for a call
that outlasted its time limit or was cancelled, for a refused token, for a tool use, or to start another.

#### Scenario: The sign-in shows no log record
- **GIVEN** the engine `claude` without a token
- **WHEN** the install command runs on a terminal and the owner completes the CLI's sign-in
- **THEN** the terminal shows no line with `"msg":"engine exited"` between the CLI's dialogue and `Duq is installed.`

#### Scenario: An unexpected exit of the Claude CLI is logged
- **GIVEN** a running core with the engine `claude` that has answered a message of the owner
- **WHEN** the CLI's process in the core's container is killed from outside
- **THEN** the core's log holds one line with `"msg":"engine exited"` and the field `status`
- **AND** the owner's next message is answered

### Requirement: The Claude sign-in hands the owner's terminal back whole
`duq login` with the engine `claude` SHALL stop reading the owner's terminal when the CLI exits, before it returns.
What the owner's terminal sends after the CLI has exited, a terminal's late reply to a query among it, SHALL reach the
terminal's next reader unchanged.

#### Scenario: Pipeline: A late reply of the terminal reaches its next reader
- **GIVEN** a program on the sign-in's pseudo-terminal that queries the terminal (DA1) and exits
- **WHEN** the owner's terminal answers only after the sign-in's pass-through has returned
- **THEN** the next reader of the owner's terminal reads the whole reply

#### Scenario: The prompt after a Claude sign-in holds no terminal reply
- **GIVEN** the engine `claude` signed out
- **WHEN** the install command runs on a terminal over ssh and the owner completes the CLI's sign-in
- **THEN** the command ends with `Duq is installed.`, the check of the token ends without a key press, and the shell
  prompt after it holds nothing the owner did not type

### Requirement: The Claude sign-in link is drawn by Duq
On a terminal, `duq login` with the engine `claude` SHALL show `Open this link to sign in to Claude:`, the whole
link of the CLI under it as plain text in the accent colour alone on its line with no terminal hyperlink sequence, the
two dim hint lines of the pairing, and a QR code of the link by the rule of the pairing's QR code. Nothing the CLI
draws SHALL reach the terminal, and the installer SHALL NOT print the hint lines above this sign-in.

#### Scenario: Pipeline: The styled sign-in shows the link, the hint and the code field
- **GIVEN** the styled sign-in screen on a terminal of 100 × 30
- **WHEN** it shows a link and asks for the code
- **THEN** the output holds no `ESC]8;` sequence, and the screen shows the prompt, the link alone, the two hint lines
  and the question on rows of their own in that order, and the typed code is returned

#### Scenario: Pipeline: The link is the CLI's whole hyperlink target
- **GIVEN** the bytes the Claude CLI 2.1.351 writes on a terminal narrower than its link
- **WHEN** the adapter reads the link from them
- **THEN** the link is the whole target of the CLI's hyperlink, not the part on the first row

#### Scenario: The owner opens the Claude sign-in link from the installer
- **GIVEN** the install command run over SSH in the terminal panel of the Claude desktop application on Linux, with the
  engine `claude` signed out
- **WHEN** the sign-in step comes and the owner Ctrl+clicks the link
- **THEN** the terminal shows Duq's lines and field and none of the CLI's screen, the system browser opens the
  claude.ai authorization page without a confirmation dialog, and the code it gives, pasted into the field, ends the
  install with `Duq is installed.`

#### Scenario: The owner copies the Claude sign-in link on a narrow terminal
- **GIVEN** the install command run over SSH in the terminal panel of the Claude desktop application on Linux,
  narrower than the link, with the engine `claude` signed out
- **WHEN** the owner triple-clicks the link, presses Ctrl+Shift+C and pastes into the browser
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

### Requirement: The Claude sign-in stops when the CLI's output is not what Duq expects
`duq login` with the engine `claude` SHALL wait for the CLI's link at most the link limit from the start of the CLI,
and for the CLI's token or refusal of the code at most the outcome limit from typing the owner's code. When a limit
passes, it SHALL stop the CLI, keep nothing, and exit with the status 1 and an error that names the CLI, its version
when its banner shows one, what was awaited and the limit, and says that the output of the installed Claude CLI is not
what Duq expects.

#### Scenario: Pipeline: The wait for the link stops at its limit
- **GIVEN** the output the Claude CLI 2.1.351 writes before its link, and a link limit of 30 seconds
- **WHEN** the limit passes before a link
- **THEN** the sign-in fails with `the Claude CLI 2.1.351 showed no sign-in link within 30 seconds: the output of the
  installed Claude CLI is not what Duq expects`

#### Scenario: Pipeline: A link within the limit is taken
- **GIVEN** the output the Claude CLI 2.1.351 writes up to its code field
- **WHEN** the sign-in waits for the link with a limit that has not passed
- **THEN** it takes the CLI's link

#### Scenario: Pipeline: The wait for the outcome of the code stops at its limit
- **GIVEN** the screen of the Claude CLI 2.1.351 with its link, and an outcome limit of 120 seconds
- **WHEN** the limit passes with neither a refusal nor the end of the CLI's output
- **THEN** the sign-in fails with `the Claude CLI 2.1.351 showed neither a token nor a refusal of the code within 120
  seconds: the output of the installed Claude CLI is not what Duq expects`

#### Scenario: Pipeline: A CLI without a version on its screen is named without one
- **GIVEN** output without the CLI's banner
- **WHEN** the link limit passes
- **THEN** the error starts with `the Claude CLI showed no sign-in link`

### Requirement: The Claude sign-in's time limits are configured
`duq login` SHALL read the link limit from `DUQ_ENGINE_SIGNIN_LINK_TIMEOUT` and the outcome limit from
`DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT`, numbers of seconds above zero, and SHALL exit with the status 1 and an error naming
the variable when one is absent or not above zero. `deploy/.env.example` SHALL hold `30` and `120`.

#### Scenario: Pipeline: The sign-in refuses to start without its time limits
- **WHEN** `duq login` runs without `DUQ_ENGINE_SIGNIN_LINK_TIMEOUT`, or with `DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT` set
  to `0`
- **THEN** it exits with the status 1 and one error line naming that variable

#### Scenario: The installer writes the sign-in's time limits
- **WHEN** the install command has run on the production server
- **THEN** its `.env` holds `DUQ_ENGINE_SIGNIN_LINK_TIMEOUT=30` and `DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT=120`

### Requirement: The owner's code is awaited without a limit
The wait of the Claude sign-in for the owner to paste the code SHALL have no limit.

#### Scenario: The owner may take longer than the limits to paste the code
- **GIVEN** the install command on the owner's terminal with the engine `claude` signed out
- **WHEN** the owner waits at the field `Paste the code from the page` for more than three minutes, then pastes the
  code of the page
- **THEN** the install ends with `Duq is installed.`, and the owner's next message is answered

### Requirement: The pipeline checks the sign-in link of the Claude CLI an installation gets
The pipeline SHALL install the Claude CLI with the adapter's installer command at the time of its run, SHALL start the
adapter's sign-in on it up to the link, and SHALL fail when the adapter takes no link within the link limit, when the
link is not a claude.ai authorization address, or when the CLI's screen shows no version equal to the one the CLI
reports. It SHALL complete no sign-in.

#### Scenario: Pipeline: The installed Claude CLI shows its sign-in link
- **GIVEN** the Claude CLI installed by the adapter's installer command into a temporary home
- **WHEN** the adapter starts its sign-in and waits for the link with the link limit of `deploy/.env.example`
- **THEN** it takes a link `https://claude.ai/oauth/authorize?…`, the CLI's screen shows the version the CLI
  reports, and the CLI is stopped without a code
