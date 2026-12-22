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

### Requirement: engine-claude is built of these packages
The capability SHALL be built of `internal/engine/claude` (the adapter of the Claude Code CLI),
`internal/engine/process` (what the adapters of a runtime share), `internal/engine/mcpbridge` (a step's tools
offered to a runtime over MCP), `internal/engine/transcript` (the text of a conversation's history) and the doubles
`internal/engine/process/processtest`, each with one strict depguard rule in `.golangci.yaml`.

#### Scenario: Pipeline: The linter holds the import rules of engine-claude
- **WHEN** the pipeline runs `golangci-lint run`
- **THEN** it passes, and an import added to one of these packages that its rule does not allow fails it

### Requirement: The doubles of processtest
`internal/engine/process/processtest` SHALL hold the process of a runtime in a test and `Bridge`, the listener of a
bridge in the test's process, which a runtime of the test reaches as an `http.RoundTripper`.

#### Scenario: Pipeline: The tools of a step reach the runtime of a test through Step
- **GIVEN** an adapter of a runtime whose bridge listens on a `processtest.Bridge`
- **WHEN** a step offers a tool and the runtime calls it as the adapter's configuration names the server
- **THEN** the step's reply holds the call and its response

### Requirement: The package internal/engine/claude is the adapter of the Claude Code CLI
`internal/engine/claude` SHALL hold the adapter `claude`: the CLI's command and environment, its stream-json lines,
its MCP configuration file, and the sign-in on the CLI's screen (`signin.go`, the one file that reads a screen). It
SHALL import the standard library, `internal/engine`, `adapter`, `process`, `mcpbridge`, `transcript`,
`internal/dialog`, `internal/atomicfile` and the libraries of this capability. Only the registry SHALL import it.

#### Scenario: Pipeline: The Claude adapter is imported by the registry only
- **WHEN** a file outside `internal/engine/registry` imports `internal/engine/claude`
- **THEN** the linter fails the pipeline

### Requirement: The package internal/engine/process is what the adapters of a runtime share
`internal/engine/process` SHALL hold `Timed`, the bound of a step; `Process`, a started runtime; and `Kept[R]`, the
runtime kept between steps with its bridge. It SHALL import the standard library, `internal/engine`, `adapter`,
`mcpbridge`, `internal/dialog` and `internal/tools`. Only `internal/engine/native`, `claude` and `antigravity`
SHALL import it, and `native` SHALL use `Timed` alone.

#### Scenario: Pipeline: A step that fails after its context ended returns the context's error
- **GIVEN** `process.Timed` with a time limit on the fake clock and a stop that returns an error
- **WHEN** the caller's context ends first, and in another run the time limit ends first
- **THEN** the first returns the context's error and the second `engine.ErrTimeout`, each joined with the stop's error

### Requirement: The package internal/engine/mcpbridge offers a step's tools over MCP
`internal/engine/mcpbridge` SHALL hold `Bridge`, a streamable HTTP MCP server named `duq` whose requests carry its
bearer value, served by the `Listen` it is given, which is `Loopback`, a listener of the loopback address, in the
adapters; it SHALL record the tool parts of a step. It SHALL import the standard library,
`github.com/modelcontextprotocol/go-sdk/mcp`, `internal/dialog`, `internal/tools` and `internal/version`. Only
`internal/engine/process`, `claude` and `antigravity` SHALL import it.

#### Scenario: Pipeline: A request without the bridge's bearer value is refused
- **GIVEN** a bridge that has offered a step's tools
- **WHEN** a request arrives with another `Authorization` value, and with none
- **THEN** each is answered 401, and no tool is called

### Requirement: The package internal/engine/transcript is the text of a history
`internal/engine/transcript` SHALL hold the one function `Prompt`, which gives of a request and whether the session is fresh one text
per message after the last assistant message, preceded in a fresh session by the summary and by
`<conversation_history>` of the earlier messages with their tool parts. It SHALL import the standard library,
`internal/engine` and `internal/dialog`; only `claude` and `antigravity` SHALL import it.

#### Scenario: Pipeline: A fresh session is given the history and a kept one only the new messages
- **GIVEN** a request with a summary, an assistant message with a tool call and its response, and a last user message
- **WHEN** `Prompt` is called with `fresh` true, and with `fresh` false
- **THEN** the first returns the summary, the history block with `<tool_call>` and `<tool_call_response>`, and the
  user's text; the second returns the user's text alone

### Requirement: The interface process.Runtime and the frame Kept
`process.Runtime` SHALL be a comparable runtime that gives its `Process`. `Kept`, built by `NewKept` with the
adapter's configuration and its bridge, SHALL offer `Run`, which runs one step with the bridge's offer of the step's
tools; `Running`, the kept runtime when it serves the step, else a new one started in its place; `Stop`; and `Close`.
After `Close`, `Run` SHALL return `engine.ErrClosed` and run no step.

#### Scenario: Pipeline: A kept runtime is started again when it does not serve the step
- **GIVEN** a kept runtime of the doubles of `processtest`
- **WHEN** `Running` is called with a `serves` that reports true, then with one that reports false, and `Run` is
  called after `Close`
- **THEN** the first returns the kept runtime, the second stops it and returns the one `start` returns, and `Run`
  returns `engine.ErrClosed` without running its step

### Requirement: A started runtime
`process.Start` SHALL start a runtime's command with pipes and log every line of its standard error, of any length,
as `engine stderr`. `Process` SHALL offer its input and output, whether it runs, the error of its wait (`Err`),
`Kill` and `Stop`; an exit neither `Kill` nor `Stop` asked for SHALL be logged
once as `engine exited` with `status`.

#### Scenario: Pipeline: An exit nobody asked for is logged and an asked one is not
- **GIVEN** two processes built by `process.New` over the streams of a test
- **WHEN** the wait of the first returns by itself, and the second is stopped by `Stop`
- **THEN** the log holds one record `engine exited` with the first's `status`, and none for the second

### Requirement: A stopped runtime logs nothing later
`Stop` of a runtime started by `process.Start` SHALL return once the runtime has exited and the last line of its
standard error is logged, also while a child of the runtime still holds its standard error, and nothing of that
standard error SHALL be logged after it.

#### Scenario: Pipeline: Stop returns though a child holds standard error
- **GIVEN** a runtime started by `process.Start` that leaves a running child holding its standard error and wrote
  `first` and then `last words` without a newline to it
- **WHEN** it is stopped by `Stop`
- **THEN** `Stop` returns while the child still runs, and the log holds `first` and `last words` and nothing after

#### Scenario: Pipeline: A runtime's last line of standard error is logged though it exited before Stop
- **GIVEN** a runtime started by `process.Start` that writes `last words` without a newline to its standard error
  and exits
- **WHEN** its exit is awaited by `Err` and it is stopped by `Stop` at once, 500 times in a row
- **THEN** the log holds `last words` every time

### Requirement: The bridge of a step
`mcpbridge.New` SHALL make a bridge served by the listener it is given, with a fresh random bearer value, the text
of `crypto/rand.Text`. `Offer` SHALL make a provider's tools the step's and return the bridge's URL, the
`Authorization` value and the tools, nothing when there are none. `Close` SHALL stop the server.

#### Scenario: Pipeline: The bridge refuses a request without its bearer value
- **GIVEN** a bridge that offers a step's tools
- **WHEN** a request comes with no `Authorization`, another scheme or another bearer value
- **THEN** it is answered with the status 401

### Requirement: Taken ends the step of the bridge
`Taken` SHALL end the step and return its parts and the first error its provider returned.

#### Scenario: Pipeline: A tool called outside a step is refused
- **GIVEN** a bridge whose step was taken
- **WHEN** the runtime calls a tool of that step
- **THEN** the call fails with `no active step`, and the provider is not called

### Requirement: What engine-claude stores
The capability SHALL store no row and no secret of the store. In the engine's directory, on the volume
`engine-data`, it SHALL keep the file `credential`, mode 0600, the subscription token (`engine-isolation`), and
write `claude/mcp.json`, mode 0600, the address and bearer value of the bridge; the CLI keeps its sessions under
`claude/`. The bearer value SHALL be kept in memory only.

#### Scenario: Pipeline: The MCP configuration is a file only its owner reads
- **GIVEN** an empty engine directory
- **WHEN** the adapter writes the MCP configuration for a bridge's address and bearer value
- **THEN** `claude/mcp.json` has the mode 0600 and names the server `duq` with that address and `Authorization`

### Requirement: The configuration of engine-claude
The adapter SHALL read no variable. It is given `adapter.Config`: `Model` of `models.json`, `Timeout`, `Place.Command`,
`Place.Dir` and `Place.Path` (`engine-isolation` states their variables). It SHALL start the CLI with exactly `HOME`,
`PATH`, `CLAUDE_CONFIG_DIR`, `DISABLE_AUTO_COMPACT=1`, `CLAUDE_CODE_DISABLE_AUTO_MEMORY=1`, `DISABLE_AUTOUPDATER=1`
and, with a token, `CLAUDE_CODE_OAUTH_TOKEN`.

#### Scenario: Pipeline: The Claude CLI is started with the PATH of its configuration
- **GIVEN** a process whose environment holds another `PATH` and `ANTHROPIC_API_KEY`
- **WHEN** the adapter builds the CLI's command from a configuration whose `Place.Path` is `/opt/bin`
- **THEN** the command's environment holds `PATH=/opt/bin`, the five other variables of a command without a token,
  and no other

### Requirement: The libraries of engine-claude
The capability SHALL use `github.com/modelcontextprotocol/go-sdk` (the bridge), the standard library's `uuid` (a
session's identifier), and for the sign-in `github.com/creack/pty`, `github.com/vito/midterm` (the CLI's screen),
`github.com/charmbracelet/x/ansi`, `github.com/muesli/cancelreader` and `golang.org/x/term`. Written by hand SHALL be
only the CLI's stream-json lines and the token's reading off the screen, a workaround.

#### Scenario: Pipeline: A control sequence cut between two writes passes whole
- **GIVEN** the sign-in's pass-through after the token has appeared on the CLI's screen
- **WHEN** the CLI's output brings a control sequence in two writes, with text around it
- **THEN** the owner's terminal receives the sequence whole and none of the text
