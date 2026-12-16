## ADDED Requirements

### Requirement: The Claude engine runs the Claude Code CLI
The engine adapter `claude` SHALL run the Claude Code CLI as a child process, one process per step, with the system
text of the request in place of the CLI's own, with no tools, and with the model of the configuration. It SHALL pass
every scenario of the engine conformance suite.

#### Scenario: Core answers through the Claude engine
- **GIVEN** a running core with the engine `claude`, the Claude CLI double and a signed-in runtime
- **WHEN** the owner sends `hello`
- **THEN** the answer is `echo: hello`
- **AND** the data of `model.replied` holds the reasoning `thinking: hello`, the usage
  `{"input_tokens":100,"output_tokens":10}` and a session that is not empty

#### Scenario: Claude engine names the model of the configuration
- **GIVEN** a running core with the engine `claude` and the model `m-1`
- **WHEN** the owner sends `!model`
- **THEN** the answer is `echo: m-1`

#### Scenario: Claude engine counts cached tokens as input
- **GIVEN** a running core with the engine `claude`
- **WHEN** the owner sends `!cached`, to which the double reports 2 input tokens, 90 tokens written to the cache, 8
  tokens read from it and 10 output tokens
- **THEN** the usage of `model.replied` is `{"input_tokens":100,"output_tokens":10}`

### Requirement: The Claude engine is paid by the subscription only
The adapter SHALL NOT let `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN` or `CLAUDE_CODE_OAUTH_TOKEN` of the core's
environment reach the CLI.

#### Scenario: API key of the environment does not reach the CLI
- **GIVEN** a running core with the engine `claude` and `ANTHROPIC_API_KEY` in its environment
- **WHEN** the owner sends `!credentials`
- **THEN** the answer is `echo: none`

### Requirement: The owner signs the Claude engine in with the CLI
`duq login` with the engine `claude` SHALL run the sign-in of the CLI on its terminal, and `duq login --status` SHALL
report what the CLI reports. A step on a signed-out CLI SHALL fail with the signed-out error.

#### Scenario: Login runs the sign-in of the CLI
- **GIVEN** the engine `claude` with a signed-out runtime
- **WHEN** `duq login` runs and the code the double asks for is entered
- **THEN** it exits with 0, and `duq login --status` exits with 0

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
- **THEN** the `.env` of the production server holds the same `DUQ_ENGINE` as before
- **AND** the owner sends a message and gets an answer
