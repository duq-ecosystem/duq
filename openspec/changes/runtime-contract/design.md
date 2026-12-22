## Context

The engine port `engine.Engine` (`A-11`) has five implementations: the adapters `native`, `claude` and
`antigravity`, the gRPC client `remote.Client`, and the engine in memory of the tests. Each adapter has its own tests
of what a step does with a tool, a text and a usage, and they disagree (see `proposal.md`). The two adapters of a
vendor's CLI start their runtime by `process.Start`, which kills one process and reads the pipes around the children
that survive it.

The change is written from `origin/master` after `claude-token-question`, and from the open delta of
`structure-engines` where it adds a requirement.

## Goals / Non-Goals

**Goals:** one way to stop a runtime with everything it started; one contract of a step, stated at the port and held
by one suite every implementation runs; less code in every package it touches.

**Non-Goals:** a new behaviour of the application (`internal/agent` is not touched); another client of the model
provider; a change of the sign-in; a variable, a table, a timer.

## Decisions

### D-1. A runtime is a process group, and the group is killed

`process.Start` sets `cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}`: the kernel makes the child the leader
of a new group whose id is the child's pid, and every process the runtime starts is born into that group.
`Process.Kill` calls `syscall.Kill(-pid, syscall.SIGKILL)`, which signals every process of the group; `ESRCH`, the
group is already gone, is not an error. The goroutine that waits for the command calls the same kill after
`cmd.Wait` returns, so a runtime that exits by itself leaves no child either, then waits for the copy of standard
error to reach its end, then closes `exited`. `Stop` is: kill the group, wait for `exited`, close the read end of
standard output. Once `exited` is closed, `Kill` and `Stop` signal nothing: the runtime's pid may be another
process's by then (the standard library's `os.ErrProcessDone` guards the same), and `ESRCH` would not show it. The
one kill after the exit is the waiting goroutine's own, right after `cmd.Wait`.

With every holder of the pipes dead, the pipes reach their end by themselves. What goes: `drain`, the type `output`
with its read deadline, and the branch of `Stop` that gave up on standard error. The two `os.Pipe` pairs stay:
`cmd.Wait` with an `io.Writer` or `StdoutPipe` ties the wait to the pipe, and the adapter reads standard output
after the exit.

A step of the Claude adapter that passes its time limit now ends: `step.Timed` stops the runtime, the group dies,
the scanner of the CLI's output reaches the end, and the step returns `engine.ErrTimeout`.

Rejected: `exec.Cmd.Cancel` with `exec.CommandContext` (the runtime outlives the step whose context started it, so
there is no context whose end means "stop"); `exec.Cmd.WaitDelay` (a duration that bounds the wait, a timer the
change does not need); `Pdeathsig` (kills on the parent's death, not on the runtime's stop).

Not done: the sign-in commands that run on the owner's terminal keep the terminal's group, or they would leave its
foreground and be stopped at their first read.

The integration test `TestStopReturnsThoughAChildHoldsStandardError` is reversed. The runtime of the test starts a
child that never exits by itself and holds the runtime's standard output and error. After `Stop` (and, in a second
test, after `Kill`, and after the runtime's own exit) the test reads the read end of a pipe the child held to its
end: the end comes only when every holder is dead. The process table is not asked (`kill(pid, 0)` answers for a
zombie too).

### D-2. The contract of a step is stated at the port and held by one suite

`internal/engine/enginetest` gains:

- `Script`, what the model does in a step: a list of model calls, each with its reasoning, its text, its tool calls
  (name, arguments) and its usage, the last without tool calls; and whether the runtime reports a usage at all.
- `Scripted(script) engine.Engine`, the engine in memory that plays a script by the contract.
- `Contract(t, func(t *testing.T, script Script) engine.Engine)`, the suite. Each case builds an engine for its
  script and runs one step with the recording provider of `toolstest`.

Cases, one per scenario of the delta: an answer; an offered tool call with the parts call, response, text; text
before and after a tool call, in the reply and in the reports to the watcher; two model calls, the usage of the
second; a tool that was not offered, not run and not failing the step; an answer without usage, an error whose text
begins with `engine.ErrNoUsage`'s; an error of `Request.Tools.Call`, which fails the step with that error.

Each implementation gives the suite a function that turns a script into what its outside system would send: the
native adapter an `http.RoundTripper` that answers each completion with the script's next call as a stream; the
Claude adapter a process of `processtest` that writes the stream-json lines of the script and calls the bridge
through `processtest.Bridge`; the Antigravity adapter the ACP agent of its tests that sends the chunks, the
permission requests and the tool calls; `remote.Client` a `bufconn` pair over `Scripted`; the engine in memory
`Scripted` itself. A test may answer for an outside system with what it prepares (`A-14`); nothing of it is working
code. The adapters' own tests of the same cases are deleted with the task that adds the suite to that adapter.

The suite checks the text of an error, not its identity: over gRPC an error is its text (D-5), and the owner is
shown the text.

### D-3. What every adapter does for the contract

| Rule | `native` | `claude` | `antigravity` |
|---|---|---|---|
| Tool not offered | The name is looked up in `Request.Tools.List`'s result of the step; a name that is absent, or any name without a provider, is answered to the model with the text of `tools.UnknownTool`, no part is recorded, the loop goes on | The CLI refuses it itself (`--tools ""`, `--strict-mcp-config`, `--allowedTools mcp__duq__*`; a `-p` run denies what would ask). The adapter's kill on a foreign `tool_use` is deleted | `reject_once`, as today; the `rejected` flag and its error are deleted |
| Text | The text of the last completion, as today | The text is dropped at a `tool_use`, as today, now by `step.Written` | The text is dropped in `RequestPermission` (the runtime asks for every tool, `toolPermission: strict`) |
| Usage | The last completion's, the sum is deleted | The last `message_start`'s input and cache counts and the last `message_delta`'s output count, read off the stream events the CLI already sends with `--include-partial-messages` | The prompt's usage less the usage the runtime reported before the prompt's last model call (fact 3) |
| No usage | `engine.ErrNoUsage`, as today | `engine.ErrNoUsage` when the stream held no such event | `engine.ErrNoUsage`, wrapped with ` The Antigravity CLI said: <last chunk>` when the last chunk is the runtime's report, which begins with `⚠` |
| No text | Returned as a reply; the application decides (`internal/agent/turns.go`), the adapter's own `ErrNoText` is deleted | as today | as today |

`engine.ErrToolRejected` is deleted from the port. A model that reaches for a tool it was not offered is told so and
answers; the owner's decision of 22.12.2026 is that a failure that reaches the model is shown to the model with its
reason.

### D-4. `internal/engine/step`: the bound of a step and what was written so far

`step.Timed` is `process.Timed` moved, unchanged. `step.Written` replaces the three collectors (`progress` of
`claude`, the fields of the ACP client, `written` of `native`): `Reasoning(text)`, `Text(text)`, `ToolCalled()`,
which drops the text, and `Message()`, the message of `engine.Message` it also reports to the watcher after every
change. `internal/engine/process` keeps `Process`, `Start` and `Kept` and is imported by the two adapters of a
runtime only; `native` no longer imports the package that controls processes.

`process.Kept` takes the adapter's configuration and holds it with the function that starts a command, which the two
adapters repeated. `Kept.closed` and `engine.ErrClosed` are deleted: the composition root closes an engine once,
after the last step.

### D-5. The engine service `duq.engine.v2`

`proto/duq/engine/v2/engine.proto` is the v1 file without `FailureKind`, without `Failure.kind` and without
`RunStart.offers_tools`. `remote.Server` gives the served engine a provider when the request lists a tool and none
otherwise. `remote.Client` returns a `Failure` as an error of its text, keeps `engine.ErrUnreachable` for gRPC's
`Unavailable`, holds the `*grpc.ClientConn` and closes it in `Close`, so the wrapper `remoteEngine` of `cmd/duq` is
deleted. The handler of `Run` waits for the goroutine that reads the stream (`<-ended`) after its last send; the
reader ends when the client half-closes or the stream's context ends.

**Buf.** The pipeline runs `buf breaking` with `use: FILE`. Deleting an enum value, an enum or a field fails
`ENUM_VALUE_NO_DELETE`, `ENUM_NO_DELETE` and `FIELD_NO_DELETE`, and Buf has no per-line ignore for breaking rules.
The repository already retired `duq/node/v1/link.proto` by deleting the file and naming it under
`breaking.ignore_only.FILE_NO_DELETE`; the engine service is retired the same way: a new package with a new
version, the old file deleted and named there. The rules stay whole for every file that remains. Both ends of the
service are built from one image and deployed together, so no v1 client meets a v2 server. Rejected: `ignore_only`
of `ENUM_NO_DELETE`, `ENUM_VALUE_NO_DELETE` and `FIELD_NO_DELETE` for the file, which switches three rules off for
the file for good.

**The bound of a message.** Neither end sets `MaxRecvMsgSize`, so gRPC's default of 4 MiB holds and a larger
message fails the step with gRPC's `ResourceExhausted` text. The delta states this; no variable is added.

### D-6. The history is escaped, and a tool call has its own identifier

`transcript.Prompt` passes every text of a message and every attribute value through `html.EscapeString`, which
escapes `<`, `>`, `&`, `'` and `"` and nothing else; attributes are written with `"%s"` in place of `%q`. Rejected:
`xml.EscapeText`, which also rewrites newlines and tabs, and so changes every multi-line message.

The bridge names a tool call by `rand.Text()` (`crypto/rand`, 26 characters, at least 128 bits) in place of the
JSON-RPC request id, which a runtime numbers from one in every session and so repeats in the journal.
`objectSchema` is deleted: the tools the bridge lists are Duq's own and those of the discovery, whose schemas are
objects, and `mcp.Server.AddTool` already requires it.

### D-7. Antigravity: one name of a tool, one place of the MCP server

`unprefixed` accepts one form, the tool's name behind `mcp_duq_`; the forms `mcp__duq__`, `duq/` and
`call_mcp_tool` are deleted. The agent file no longer names the MCP server: every session request names it
(`structure-engines`), and that is the place the runtime reads it from in a loaded session too. The agent file's
`inheritMcp` stays `true` when the step offers tools and `false` when it offers none, with `mcpServers: []` always:
an agent of the file uses only the MCP servers it inherits, and the server Duq offers is the one the session request
names, so without `inheritMcp` the agent would be given no tool of Duq.

Both rest on facts of the vendor's runtime that only production shows; see below.

### D-8. Small removals

- `adapter.Adapter.New` returns the engine alone: no adapter returns an error from it.
- `native`: `completionResponse`, `choice` and the merged struct become one struct of the stream's chunk; the branch
  of the merge that copies `Type` is deleted (nothing reads it); a stream that reaches `[DONE]` without a finish
  reason fails with `the model provider's stream ended early.`, the text the adapter already has for a stream that
  ends without `[DONE]`.
- `cmd/duq/login.go`: `signInPlace` and its three methods become the function `credentials(adapter, name, dir,
  store)`; `dirCredentials` and `dirError` are deleted, and `runtimeError` names `DUQ_ENGINE_DIR` for an error of a
  path below the engine's directory, which keeps the scenario of `structure-core` true.
- The tests `environment_test.go` of `claude` and `antigravity`, which compare the command's environment with a copy
  of the list, are deleted; the running process is read on production.
- The MCP clients the tests of `claude`, `antigravity` and `mcpbridge` each build become `processtest.Bridge.Connect`.

## Facts of production

Four facts of what a vendor's runtime does, which no document settles, bear on the requirements. Each is read on
the production installation before the code of its task (`tasks.md`, section 1). When the fact differs, the delta is
corrected and approved before the code; nothing is branched over.

1. **The form in which the Antigravity runtime names a tool of Duq's server.** Assumed: `mcp_duq_<tool>`. Read: the
   adapter already logs every rejected call as `tool rejected` with the name in the field `tool`. A build of the
   branch that accepts the assumed form alone is run on production for a turn with `connectors_list`: an answer with
   the list and no such record confirms the form; a record names the real one, which then replaces the assumed one
   in the delta.
2. **Whether the Claude CLI's stream carries the usage of each model call.** The Agent SDK's cost-tracking page says
   the result's usage covers the whole turn and each `message_start` carries the input counts of its call, the
   output count arriving in `message_delta`. Read: the lines of one turn with a tool, captured from the CLI's
   standard output at debug.
3. **Whether the usage the Antigravity runtime reports for a prompt is its last model call's.** It is not. Read on
   production on 22.12.2026: a turn with a tool recorded `input_tokens` 88590 and the next turn without one 44565,
   and so did every turn with a tool of that run. Read then off the ACP messages of the runtime 1.5.32, the version of
   production, spoken to by hand in a session with one of its own tools:

   | Message of the runtime | `used` | `turnUsage` or `usage`: input, output, cache reads |
   |---|---|---|
   | `usage_update` at the start of the prompt | 0 | none, and no `_meta` |
   | `usage_update` after the first model call | 24381 | 23570, 811, 0 |
   | `usage_update` after the second model call | 24474 | 26632, 866, 21357 |
   | the answer to `session/prompt` | | 26632, 866, 21357 |

   The runtime names the capability in its answer to `initialize`
   (`agentCapabilities._meta.antigravity.turnUsage`). `turnUsage` starts again with every prompt and adds up the
   prompt's model calls; the answer's usage is the last `turnUsage`. The difference of two neighbours is one model
   call: the second above is 3062 input tokens, 21357 cache reads and 55 output tokens, 24474 together, which is the
   `used` ACP defines as the tokens now in the context. A prompt of three model calls gave the same: 24821, 24927
   and 24987 for `used`, each the difference of its `turnUsage` from the one before. So the adapter keeps the usage
   of the latest usage update and of the one before it, and reports the answer's usage less the latter. `used` alone
   is not taken: it is one number, and `Reply.Usage` holds the input, the output and the cache reads of the call. A
   usage update whose `_meta.antigravity` does not decode is an error of its handler, which the ACP library logs.
4. **What the Antigravity runtime does when it is ended during a prompt.** Read on production on 22.12.2026: the
   runtime was ended by `SIGTERM` during a prompt, and the owner was told `the engine reported no usage.`, not
   `the engine exited: <status>`. Read off the ACP messages of the runtime 1.5.32 ended the same way: it answers the
   prompt `{"stopReason":"end_turn"}` without usage, and its process exits with the status 0 about a quarter of a
   second later. When the answer arrives the runtime runs and its connection is open, so the adapter has an answer
   without usage and no error of the connection, and nothing in the answer tells this prompt from one the runtime
   ends and outlives. Telling them apart would take a wait for an exit that, for a runtime that stays, never comes;
   no such wait is added, and the call stays what the requirement names it, a prompt without usage. A runtime that
   is killed (`SIGKILL`) answers nothing: the connection ends, and the call fails with `the engine exited: signal:
   killed`.

## Structure

### Packages

| Package | After the change | Imports | Imported by |
|---|---|---|---|
| `internal/engine` | The port; without `ErrToolRejected` and `ErrClosed` | standard library, `dialog`, `tools` | as today |
| `internal/engine/step` (new) | `Timed`, `Written` | standard library, `engine`, `dialog` | `native`, `claude`, `antigravity`, `process` |
| `internal/engine/process` | `Process`, `Start`, `Kept` | standard library, `engine`, `adapter`, `step`, `mcpbridge`, `dialog`, `tools` | `claude`, `antigravity`, `processtest` |
| `internal/engine/enginetest` | The doubles, `Script`, `Scripted`, `Contract`, `CredentialsContract` | as today, `tools` | tests |
| `internal/engine/native`, `claude`, `antigravity` | As today, with `step` | their rule and `step` | `registry` |
| `internal/engine/transcript` | `Prompt`, escaped | standard library (`html`), `engine`, `dialog` | `claude`, `antigravity` |
| `internal/engine/mcpbridge` | Without `objectSchema`, identifiers of `crypto/rand` | as today | as today |
| `internal/engine/remote` | Over `internal/gen/duq/engine/v2` | as today | `cmd/duq` |
| `proto/duq/engine/v2`, `internal/gen/duq/engine/v2` | The service; v1 deleted | — | `remote` |

`.golangci.yaml` gains the depguard rule of `internal/engine/step` and loses `process` from the rule of `native`;
`AGENTS.md` and `docs/architecture.md` gain the row of the package. Two rules of test doubles grow, for the tests the
change writes: the rule of `enginetest` (engine-double) gains `internal/tools` and `internal/tools/toolstest`, as
`Scripted` runs the tools a step offers and `Contract` offers them through the recording provider; the rule of
`processtest` (process-double) gains `github.com/modelcontextprotocol/go-sdk/mcp`, as `Bridge.Connect` is the one MCP
client of the adapters' tests, through which the fake runtimes call the tools the bridge offers. No other rule
changes.

### Ports

`engine.Engine` keeps `Step` and `Close`. `adapter.Adapter.New` loses its error. `process.NewKept` gains the
configuration. No port is added.

### Stored

Nothing is added. The agent file of the Antigravity runtime loses the bridge's address and bearer value.

### Configuration

No variable is added, removed or renamed.

### Libraries and where their documentation was read

| Call | Read in |
|---|---|
| `syscall.SysProcAttr.Setpgid`, `Pgid` | `go doc syscall.SysProcAttr` of the Go version of `go.mod`; `setpgid(2)` |
| `syscall.Kill(-pid, SIGKILL)`, `ESRCH` | `go doc syscall.Kill`; `kill(2)`, "If pid is less than -1" |
| `exec.Cmd.Cancel`, `exec.Cmd.WaitDelay` (rejected) | `go doc os/exec.Cmd` |
| `html.EscapeString` | `go doc html.EscapeString` |
| `crypto/rand.Text` | `go doc crypto/rand.Text` |
| `grpc.MaxRecvMsgSize`, the default of 4 MiB | `go doc google.golang.org/grpc.MaxRecvMsgSize` of the version of `go.mod` |
| `mcp.Server.AddTool`, the object schema it requires | `go doc github.com/modelcontextprotocol/go-sdk/mcp Server.AddTool` |
| Buf's breaking rules and `ignore_only` | `buf.build/docs/breaking/rules`, `buf.build/docs/configuration/v2/buf-yaml` |
| The Claude CLI's stream events and usage | `code.claude.com/docs/en/agent-sdk/cost-tracking`, `…/headless` |
| ACP `session/request_permission`, `PromptResponse.usage`, the session update `usage_update`, `_meta` | `agentclientprotocol.com`; `go doc github.com/coder/acp-go-sdk` of `PromptResponse`, `SessionUsageUpdate`, `Meta` |

No dependency is added.

### Budget: working lines, tests apart

| Task of `tasks.md` | Removed | Added |
|---|---|---|
| 2. The process group | 40 | 9 |
| 3. `step.Timed`, `step.Written`, `Kept` with the configuration, `ErrClosed` | 62 | 34 |
| 4. The suite, `Script`, `Scripted` (test support, counted) | 0 | 0 |
| 5. `native`: usage, unknown tool, one struct, no `ErrNoText`, the merge | 37 | 9 |
| 6. `claude`: no kill, the usage of the stream | 17 | 10 |
| 7. `antigravity`: the text, the failure, one prefix, the agent file, the usage of the last model call | 32 | 22 |
| 8. `transcript`, the bridge | 20 | 4 |
| 9. The engine service v2, the client, the server (generated code apart) | 60 | 6 |
| 10. `adapter.New`, `login.go`, `ErrToolRejected` | 38 | 12 |
| **Together** | **306** | **106** |

`enginetest.Script`, `Scripted` and `Contract` are about 180 lines of test support in a package only tests import;
the adapters' tests they replace are about 420 lines. The working code shrinks by about 200 lines, the tests by
about 240.

## Risks / Trade-offs

- **A runtime that starts a daemon on purpose** would lose it at the stop. Neither CLI is documented to need one
  between steps; the production scenarios of two messages in a row on each engine show it.
- **A process that leaves the group** (`setsid`) outlives the kill and can hold a pipe; `Stop` would then wait.
  Neither runtime was seen to do so; the integration test holds the common case, and the step's time limit no
  longer depends on it, since the Claude adapter's read ends when the runtime's own end of the pipe closes with a
  killed group in every case but this one.
- **The owner sees another text** when the Antigravity runtime fails its request, and no failure where a rejected
  tool used to fail a turn. Both are stated in the delta and listed for the owner.
- **The agent file without the MCP server** rests on fact 1's neighbour: that the session request alone gives the
  runtime the server. The production scenario `Owner lists the connectors on the Antigravity engine` shows it; if it
  fails, the task is reverted and reported.

## Migration Plan

One deployment. The image holds both ends of the engine service. The engine's directory needs no step: the agent
file is written again before every start. Rollback is the previous image.

## Open Questions

Listed for the owner in the report of the change: the refusal of a tool in place of a failed step; the text of the
Antigravity failure; the retirement of `duq.engine.v1`; the bound of a message stated and not configured; the
facts of production.
