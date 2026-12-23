## ADDED Requirements

### Requirement: The Claude engine writes the messages of a running step to the CLI
The CLI SHALL be started with `--replay-user-messages`, so that it writes back each message it takes. The adapter SHALL
take messages of `Request.Joining` once the CLI has written back the message that began the step, and write each as one
more `user` line. It SHALL count the blocks of text the CLI writes back, as the CLI joins several lines into one of several
blocks. A `result` SHALL end the step when every written message was written back; otherwise the answer is kept and the step
goes on to the next `result`. No message SHALL be written after the result that ended the step.

#### Scenario: Pipeline: A recorded message during a tool is read before the one result
- **GIVEN** the recording `joined-tool`, in which two lines written while a tool runs are written back after its result as
  two lines, before the one `result`
- **WHEN** a step runs on it and is given the two messages
- **THEN** the reply is the one answer, and `Joined` is 2

#### Scenario: Pipeline: Recorded messages during an answer are read after its result
- **GIVEN** the recording `joined-answer`, in which two lines written while the model writes its answer are written back
  after its `result` as one line of two blocks, before a second `result`
- **WHEN** a step runs on it and is given the two messages
- **THEN** the reply holds the first answer, an empty line and the second, with the usage of the second model call, and
  `Joined` is 2

## MODIFIED Requirements

### Requirement: The Claude engine runs the Claude Code CLI
The `claude` adapter SHALL keep one Claude Code CLI child process between steps with the request's system text, no
built-in tool (`--tools ""`), and, when `Request.Tools` offers tools, its loopback MCP server (`mcp__duq__*`) as the
sole allowed tool source. Calls to `mcp__duq__*` SHALL run through `Request.Tools.Call`. A call of any other tool is
refused to the model by the CLI and SHALL neither fail the step nor stop the process. It SHALL keep the contract of
a step (`engine-native`).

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
- **THEN** the arguments keep `--tools ""` and `--strict-mcp-config` and pass `--replay-user-messages`, `--mcp-config`
  and `--allowedTools mcp__duq__*`
