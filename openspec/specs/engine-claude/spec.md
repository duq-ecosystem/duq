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
`duq login` with the engine `claude` SHALL run `claude setup-token` on its terminal, SHALL then ask for the token it
printed, and SHALL keep in the database a token that its check accepted. The engine SHALL be signed in while a token
is kept. A step the CLI refuses for its token SHALL fail with the signed-out error and SHALL remove the token.

#### Scenario: Login keeps the subscription token
- **GIVEN** the engine `claude` without a token
- **WHEN** `duq login` runs and the token that `claude setup-token` printed is entered after the CLI's own sign-in
- **THEN** it exits with 0, the CLI's `setup-token` has run once, and `duq login --status` exits with 0
- **AND** the table `credentials` holds the token for the engine `claude`

#### Scenario: Refused token signs the engine out
- **GIVEN** a running core with the engine `claude` and a kept token that the CLI refuses
- **WHEN** the owner sends `hello`
- **THEN** the answer is `Turn failed: the engine is signed out; run the install command on the server again.`
- **AND** `duq login --status` exits with 1, and the table `credentials` holds nothing for the engine `claude`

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
`duq login` with the engine `claude` SHALL check a pasted token by one step of the adapter with it before it keeps it.
For a token the CLI refuses (`authentication_failed`) it SHALL print `Claude refused this token.` and ask again; any
other failure of the step SHALL end `duq login` with a non-zero status and that error, keeping nothing.

#### Scenario: Refused token is asked again at sign-in
- **GIVEN** the engine `claude` without a token
- **WHEN** `duq login` runs and a token the CLI refuses is entered, then the token that `claude setup-token` printed
- **THEN** it has printed `Claude refused this token.` once and exits with 0
- **AND** the table `credentials` holds the second token for the engine `claude`
