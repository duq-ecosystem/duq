# engine-claude Specification

## Purpose

The engine adapter `claude`: Duq runs on Claude by the owner's subscription, through the Claude Code CLI kept as one
child process, with the subscription token as its sign-in.

## Requirements

### Requirement: The Claude engine runs the Claude Code CLI
The engine adapter `claude` SHALL run the Claude Code CLI as one child process that it keeps between steps, with the
system text of the request in place of the CLI's own and with no tools. It SHALL pass every scenario of the engine
conformance suite.

#### Scenario: Core answers through the Claude engine
- **GIVEN** a running core with the engine `claude`, the Claude CLI double and a signed-in runtime
- **WHEN** the owner sends `hello`
- **THEN** the answer is `echo: hello`
- **AND** the data of `model.replied` holds the reasoning `thinking: hello`, the usage
  `{"input_tokens":100,"output_tokens":10}`, which the double reports as 2 input tokens, 90 written to the cache, 8 read
  from it and 10 output tokens, and a session that is not empty

#### Scenario: Claude engine keeps its process between steps
- **GIVEN** a running core with the engine `claude`
- **WHEN** the owner sends `!process` twice
- **THEN** the two answers are equal

### Requirement: The Claude engine is paid by the subscription
The adapter SHALL give the CLI the subscription token of the sign-in and SHALL NOT let `ANTHROPIC_API_KEY` or
`ANTHROPIC_AUTH_TOKEN` of the core's environment reach it: with one of them the CLI bills the API instead.

#### Scenario: API key of the environment does not reach the CLI
- **GIVEN** a running core with the engine `claude` and `ANTHROPIC_API_KEY` in its environment
- **WHEN** the owner sends `!credentials`
- **THEN** the answer is `echo: CLAUDE_CODE_OAUTH_TOKEN`

### Requirement: The subscription token is the sign-in of the Claude engine
`duq login` with the engine `claude` SHALL run `claude setup-token` on its terminal, SHALL then ask for the token it
printed, and SHALL keep the token in the database. The engine SHALL be signed
in while a token is kept. A step the CLI refuses for its token SHALL fail with the signed-out error and SHALL remove
the token.

#### Scenario: Login keeps the subscription token
- **GIVEN** the engine `claude` without a token
- **WHEN** `duq login` runs and the token `t-1` is entered after the CLI's own sign-in
- **THEN** it exits with 0, the CLI's `setup-token` has run once, and `duq login --status` exits with 0
- **AND** the table `credentials` holds the token for the engine `claude`

#### Scenario: Refused token signs the engine out
- **GIVEN** a running core with the engine `claude` and a token the double refuses
- **WHEN** the owner sends `hello`
- **THEN** the answer is `Turn failed: the engine is signed out; run the install command on the server again.`
- **AND** `duq login --status` exits with 1, and the table `credentials` holds nothing for the engine `claude`

### Requirement: The Claude engine names the failures of the CLI
A usage limit of the subscription SHALL fail the step with `the Claude subscription's usage limit is reached.`, and
any other error the CLI reports with `the Claude CLI failed: <text>`.

#### Scenario: Usage limit of the subscription is named
- **GIVEN** a running core with the engine `claude`
- **WHEN** the owner sends `!limit`
- **THEN** the answer is `Turn failed: the Claude subscription's usage limit is reached.`

#### Scenario: Error of the CLI is shown with its text
- **GIVEN** a running core with the engine `claude`
- **WHEN** the owner sends `!fail`
- **THEN** the answer is `Turn failed: the Claude CLI failed: the double failed the call`

### Requirement: Production keeps its engine after the Claude engine
The deployment of this change SHALL leave the production server on the engine it runs.

#### Scenario: Pipeline: production answers on its engine after the Claude engine
- **WHEN** the commit of this change is deployed by the pipeline
- **THEN** the `.env` of the production server holds the same `DUQ_ENGINE` as before and no `DUQ_ENGINE_MODEL`
- **AND** the owner sends a message and gets an answer
