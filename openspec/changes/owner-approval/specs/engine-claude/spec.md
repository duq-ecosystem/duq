## MODIFIED Requirements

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
