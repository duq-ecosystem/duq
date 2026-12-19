# engine-claude Specification

## Purpose

The engine adapter `claude`: Duq runs on Claude by the owner's subscription, through the Claude Code CLI kept as one
child process, with the subscription token as its sign-in.

## Requirements

### Requirement: The Claude engine runs the Claude Code CLI
The `claude` adapter SHALL keep one Claude Code CLI child process between steps with the request's system text, built-in
tools disabled (`--tools ""`), and, when `Request.Tools` offers tools, its loopback MCP server (`mcp__duq__*`) as the
sole allowed tool source. Calls to `mcp__duq__*` SHALL run through `Request.Tools.Call`, while any built-in `tool_use`
SHALL fail the call and stop the process. It SHALL keep the engine adapter contract.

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

#### Scenario: Pipeline: Claude CLI arguments allow only Duq's loopback MCP server when tools are present
- **WHEN** the `claude` adapter builds CLI arguments with a loopback MCP configuration file
- **THEN** the arguments keep `--tools ""` and `--strict-mcp-config` and pass `--mcp-config` and
  `--allowedTools mcp__duq__*`, and a `tool_use` block for `mcp__duq__read_note` does not trigger the built-in tool
  rejection

### Requirement: The Claude engine is paid by the subscription
The adapter SHALL give the CLI the subscription token of the sign-in and SHALL NOT let `ANTHROPIC_API_KEY` or
`ANTHROPIC_AUTH_TOKEN` of the core's environment reach it: with one of them the CLI bills the API instead.

#### Scenario: API key of the environment does not reach the CLI
- **GIVEN** a running core with the engine `claude` and `ANTHROPIC_API_KEY` in its environment
- **WHEN** the owner sends a message
- **THEN** the environment of the CLI process holds `CLAUDE_CODE_OAUTH_TOKEN` and neither `ANTHROPIC_API_KEY` nor
  `ANTHROPIC_AUTH_TOKEN`

### Requirement: The subscription token is the sign-in of the Claude engine
`duq login` with the engine `claude` SHALL run `claude setup-token` on a pseudo-terminal of the owner's terminal's
size, SHALL take the token off the CLI's screen while the CLI runs, the last whole token it shows, and SHALL keep in
the file `credential` of the engine's directory a token its check accepted. The engine SHALL be
signed in while a token is kept. A step the CLI refuses for its token SHALL fail with the signed-out error and SHALL
remove the token.

#### Scenario: Login keeps the subscription token
- **GIVEN** the engine `claude` without a token
- **WHEN** the install command runs on a terminal, the owner opens the link the CLI shows on its own screen and enters
  the code of the page into the CLI's own field
- **THEN** the command ends with `Duq is installed.` without another question, and `duq login --status` exits with 0
- **AND** the file `credential` of the volume `engine-data` holds the token, the table `secrets` holds no row `engine/claude`, and the owner's next message is answered

#### Scenario: Refused token signs the engine out
- **GIVEN** a running core with the engine `claude` and a kept token that the CLI refuses
- **WHEN** the owner sends `hello`
- **THEN** the answer is `Turn failed: the engine is signed out; run the install command on the server again.`
- **AND** `duq login --status` exits with 1, and the volume `engine-data` holds no file `credential`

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

### Requirement: Only an exit of the Claude CLI that the adapter did not ask for is logged
The adapter SHALL write one log record with `"msg":"engine exited"` and `status` only when the CLI exits unexpectedly.
An exit the adapter asked for — on `Close`, after the `duq login` check, on timeout or cancellation, on a refused token,
on a rejected built-in tool use, or to start another process — SHALL write no log record.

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

### Requirement: The pipeline checks the sign-in link of the Claude CLI an installation gets
The pipeline SHALL install the Claude CLI with the adapter's installer command at the time of its run, SHALL run the
adapter's sign-in with a pseudo-terminal as the owner's terminal, and SHALL fail when that terminal does not show a
claude.ai authorization link drawn by the CLI. It SHALL then stop the sign-in, complete none, and require that it
fails.

#### Scenario: Pipeline: The installed Claude CLI shows its sign-in on the owner's terminal
- **GIVEN** the Claude CLI installed by the adapter's installer command into a temporary home
- **WHEN** the adapter's sign-in runs with a pseudo-terminal of 50 × 200 as the owner's terminal
- **THEN** that terminal shows a link `https://claude.ai/oauth/authorize?…`, and the sign-in stopped there fails

### Requirement: The Claude sign-in checks the token before it keeps it
`duq login` with the engine `claude` SHALL check the token it took by one step of the adapter, inside the
sign-in screen's check, before it keeps it. When its input is not a terminal, the CLI exits without a token on its
screen, the CLI exits with an error, the CLI refuses the token (`authentication_failed`), or the step fails, `duq login`
SHALL exit with a non-zero status and the error, keeping nothing. A code the CLI refuses SHALL be the CLI's own to show
and to ask again on its screen.

#### Scenario: Refused token fails the sign-in
- **GIVEN** the engine `claude` without a token
- **WHEN** `duq login` runs and the token the CLI showed is one the CLI refuses
- **THEN** it exits with a non-zero status, and the volume `engine-data` holds no file `credential`

#### Scenario: Pipeline: The Claude sign-in without a terminal fails at once
- **GIVEN** the engine `claude` without a token
- **WHEN** the adapter's sign-in runs with an input that is not a terminal
- **THEN** it fails with `the Claude sign-in needs a terminal`, without starting the CLI

#### Scenario: A refused Claude code stays on the CLI's screen
- **GIVEN** the install command on a terminal with the engine `claude` signed out
- **WHEN** the owner enters a code the CLI does not accept into the CLI's field
- **THEN** the terminal shows the CLI's own refusal, Duq shows nothing of its own until the CLI exits, and the volume
  `engine-data` holds no file `credential`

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
