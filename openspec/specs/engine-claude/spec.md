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
`duq login` with the engine `claude` SHALL run `claude setup-token` on its terminal, SHALL take the token the CLI
shows there, and SHALL keep in the database a token that its check accepted. It SHALL ask the owner nothing beyond what
the CLI asks. The engine SHALL be signed in while a token is kept. A step the CLI refuses for its token SHALL fail with
the signed-out error and SHALL remove the token.

#### Scenario: Login keeps the subscription token
- **GIVEN** the engine `claude` without a token
- **WHEN** the install command runs on a terminal and the owner follows the link of the CLI and enters the code the CLI
  asks for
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
it. When its input is not a terminal, the CLI shows no token, the CLI refuses the token (`authentication_failed`), or
the step fails, `duq login` SHALL exit with a non-zero status and the error, keeping nothing.

#### Scenario: Refused token is asked again at sign-in
- **GIVEN** the engine `claude` without a token
- **WHEN** `duq login` runs and the token the CLI showed is one the CLI refuses
- **THEN** it exits with a non-zero status, and the table `credentials` holds no token for the engine `claude`

#### Scenario: Sign-in without a terminal fails at once
- **GIVEN** the engine `claude` without a token
- **WHEN** `duq login` runs with an input that is not a terminal
- **THEN** it exits with a non-zero status and `the Claude sign-in needs a terminal`, without starting the CLI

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
