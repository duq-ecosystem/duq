## REMOVED Requirements

### Requirement: Production keeps its engine after the Claude engine
**Reason**: It states what one past deployment did ("the deployment of this change"), not what the engine does; no
code and no test of this repository is its subject.
**Migration**: None. That an installation keeps the engine of its `.env` is a requirement of `install`.

## ADDED Requirements

### Requirement: engine-claude is built of these packages
The capability SHALL be built of `internal/engine/claude` (the adapter of the Claude Code CLI),
`internal/engine/process` (what the adapters of a runtime share), `internal/engine/mcpbridge` (a step's tools
offered to a runtime over MCP), `internal/engine/transcript` (the text of a conversation's history) and the doubles
`internal/engine/process/processtest`, each with one strict depguard rule in `.golangci.yaml` but `processtest`,
which as a package of tests' doubles has none.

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
`internal/engine/transcript` SHALL hold the one function `Prompt(req engine.Request, fresh bool) []string`: one text
per message after the last assistant message, preceded in a fresh session by the summary and by
`<conversation_history>` of the earlier messages with their tool parts. It SHALL import the standard library,
`internal/engine` and `internal/dialog`; only `claude` and `antigravity` SHALL import it.

#### Scenario: Pipeline: A fresh session is given the history and a kept one only the new messages
- **GIVEN** a request with a summary, an assistant message with a tool call and its response, and a last user message
- **WHEN** `Prompt` is called with `fresh` true, and with `fresh` false
- **THEN** the first returns the summary, the history block with `<tool_call>` and `<tool_call_response>`, and the
  user's text; the second returns the user's text alone

### Requirement: The interface process.Runtime and the frame Kept
`process.Runtime` SHALL be `comparable` with `Process() *Process`. `Kept[R Runtime]` SHALL offer `NewKept[R](cfg
adapter.Config, bridge *mcpbridge.Bridge) *Kept[R]`, `Run(ctx, provider tools.Provider, step func(context.Context,
mcpbridge.Offer) (Answer, error)) (engine.Reply, error)`,
`Running(serves func(R) bool, start func() (R, error)) (R, error)`, `Stop() error`
and `Close() error`. After `Close`, `Run` SHALL return `engine.ErrClosed` and run no step.

#### Scenario: Pipeline: A kept runtime is started again when it does not serve the step
- **GIVEN** a kept runtime of the doubles of `processtest`
- **WHEN** `Running` is called with a `serves` that reports true, then with one that reports false, and `Run` is
  called after `Close`
- **THEN** the first returns the kept runtime, the second stops it and returns the one `start` returns, and `Run`
  returns `engine.ErrClosed` without running its step

### Requirement: A started runtime
`process.Start(cmd *exec.Cmd, log *slog.Logger) (*Process, error)` SHALL start the runtime with pipes and log every
line of its standard error, of any length, as `engine stderr`. `Process` SHALL offer `Stdin`, `Stdout`, `Running()
bool`, `Err() error`, `Kill() error` and `Stop() error`; an exit neither `Kill` nor `Stop` asked for SHALL be logged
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
`mcpbridge.New(log *slog.Logger, listen Listen) *Bridge` SHALL make a bridge served by `listen` with a fresh random
bearer value, the text of `crypto/rand.Text`. `Offer(ctx context.Context, provider tools.Provider) (Offer, error)`
SHALL make the provider's tools the step's and return `URL`, `Authorization` and `Tools`, the zero value when there
are none. `Close() error` SHALL stop the server.

#### Scenario: Pipeline: The bridge refuses a request without its bearer value
- **GIVEN** a bridge that offers a step's tools
- **WHEN** a request comes with no `Authorization`, another scheme or another bearer value
- **THEN** it is answered with the status 401

### Requirement: Taken ends the step of the bridge
`Taken() ([]dialog.Part, error)` SHALL end the step and return its parts and the first error its provider returned.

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

### Requirement: The budget of engine-claude
Working code, without blank and comment lines, SHALL be at most: `internal/engine/claude` 569, of which `signin.go`
180; `internal/engine/process` 246; `internal/engine/mcpbridge` 200; `internal/engine/transcript` 68; 1 083 in all.
Tests SHALL be at most: `claude` 402, `process` 208 and its doubles `processtest` 78, `mcpbridge` 223, `transcript`
71; 982 in all.

#### Scenario: A pull request to engine-claude states its lines
- **WHEN** a pull request changes a file of one of these packages
- **THEN** its description gives the lines of working code and of tests of the package before and after, and the
  lead merges it only when neither is above its number here
