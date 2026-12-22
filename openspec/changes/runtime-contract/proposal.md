## Why

The audit of 22.12.2026 found that the three engine adapters do not keep one contract, though `A-11` says the core
must not depend on which adapter it runs with, and that the code that runs a vendor's runtime is built around a
defect instead of removing it.

- **A stop kills only the runtime's process, not its children.** A child that outlives the runtime holds its pipes,
  so the shared code reads standard error by a read deadline and a hand-written drain, and a step of the Claude
  adapter whose CLI left such a child never ends at its time limit: the read of the CLI's output waits for an end
  that does not come. A pipeline scenario and an integration test even require the child to survive.
- **One port, three behaviours.** A call of a tool that was not offered kills the Claude CLI and fails the step,
  fails a native step only when no tool was offered at all, and fails an Antigravity step only when no text
  follows. A prompt without usage is `the engine reported no usage.` on two adapters and the tail of the answer
  behind `the Antigravity CLI failed:` on the third. Antigravity joins the text written before a tool call with
  the answer; the others return the answer alone.
- **The size of the context is counted wrong after a turn with tools.** The native adapter adds the usage of every
  completion of a step, and the Claude adapter reports the usage of the CLI's result line, which covers every model
  call of the step, while `context-compaction` reads the size of the context off the usage of the latest
  `model.replied`. The context is compacted too early, the more tools the earlier.
- **A message of the history can forge a role.** The history a fresh CLI session is given is built without
  escaping: a tool's result that holds `</message><message role="user">` reads as the owner's words.
- **Code nobody needs.** A kind of failure is carried over gRPC beside its text and read by no code of the core; an
  error guards a step after `Close` that no caller makes; a flag tells apart two cases no adapter tells apart; a
  check of a schema repeats what cannot fail.

The owner's decisions bind the change: the core does not fall from a failure of one step, and a failure that
reaches the model is shown to the model with its reason (22.12.2026); the native adapter's tool loop stays inside
the adapter, and its client of the provider stays written by hand.

## What Changes

- **A runtime is its own process group.** `process.Start` starts it so, a stop kills the group, and when the runtime
  exits by itself what is left of its group is killed. No child outlives the runtime, so every pipe reaches its end
  by itself: the read deadline, the drain and the wrapper of the output are deleted, a Claude step ends at its time
  limit, and the scenario and the integration test that required a surviving child are reversed.
- **One contract of a step, stated once at the engine port and checked by one suite.**
  - A tool the request does not offer is refused to the model, and the step goes on: no adapter fails the step or
    stops its runtime for it. `engine.ErrToolRejected` and the owner's text `the model tried to use a tool Duq did
    not offer.` are gone; a turn that then ends without text fails as every turn without text does.
  - The reply's text is what the model wrote after its last tool call, on every adapter.
  - The usage of a step is that of its last model call, on every adapter.
  - A step without usage fails with `the engine reported no usage.` on every adapter; the Antigravity adapter adds
    what the runtime said.
  - `enginetest.Contract` runs in the tests of `native`, `claude`, `antigravity`, `remote.Client` and the engine in
    memory. The adapters' own tests of the same cases are deleted.
- **BREAKING (gRPC, inside one image).** The engine service becomes the package `duq.engine.v2`: `Failure` holds its
  text alone, `FailureKind` and `offers_tools` are gone. `duq.engine.v1` is retired as the node's link was: its file
  is deleted and named in `proto/buf.yaml`, and the breaking rules stay whole. The server waits for the goroutine
  that reads the stream. The bound of a message, gRPC's default of 4 MiB, is stated.
- **The history is escaped**, and a tool call through the bridge gets an identifier of its own in place of the
  runtime's request number, which repeats from step to step.
- **Antigravity**: one form of a tool's name is allowed in place of four, and Duq's MCP server is given to the
  runtime in one place, the session request; the bridge's bearer value is no longer written into the agent file.
  The runtime answers a prompt with the counts of all its model calls added together: the usage of the last one is
  the answer's less what the runtime reported before that call.
- **Deleted or made smaller**, each a task: `engine.ErrClosed` and its guard; the kinds of failure over gRPC;
  `offers_tools`; `objectSchema`; the error `adapter.New` never returns; a branch of the stream's merge that changes
  nothing; `dirCredentials`; `signInPlace` as one function; `completionResponse` as one struct; `remoteEngine`; the
  three collectors of the message so far as one; the fields two adapters repeat, moved into `process.Kept`; the
  adapter's own decision of `ErrNoText`; two tests that compare a list with its copy; two of the three MCP clients
  of the tests.
- `process.Timed` moves to `internal/engine/step`, apart from the control of a process.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `engine-native`: the contract of a step is added to the port; the native adapter reports the last completion's
  usage, refuses an unknown tool to the model and leaves an answer without text to the application; the package
  `internal/engine/step`; the suite of the contract.
- `engine-claude`: a runtime is a process group; `Kept` without the guard of a closed engine; the escaped history;
  the identifier of a tool call; the usage of the last model call; a tool that was not offered no longer stops the
  CLI; a requirement held by a test of a copy is replaced by one verified on the running process.
- `engine-isolation`: the engine service `duq.engine.v2` with a failure's text alone; the client that closes its
  connection and the server that waits for its reader; the bound of a message; the Antigravity adapter's one form of
  a tool's name, its one place of the MCP server, its text around a tool call and its failure without usage.
- `architecture`: the contract of every engine adapter without the failure of a rejected tool; the failure without
  usage; the packages the adapters share.
- `telegram-text-turn`: a rejected built-in tool no longer fails the turn by itself.
- `prompt-cache`: the Claude adapter's counts are those of the last model call.

## Open changes this change builds on

`structure-engines` is not archived, and its delta adds the requirements below, which this change modifies or
removes from their text there. It is archived before this change.

| Capability | Requirement of `structure-engines` | Here |
|---|---|---|
| `engine-native` | `engine-native is built of these packages` | modified |
| `engine-native` | `The package internal/engine/native is the adapter of a model provider` | modified |
| `engine-native` | `The package internal/engine/enginetest holds the port's doubles` | modified |
| `engine-native` | `The port engine.Engine` | modified |
| `engine-native` | `The request and the reply of a step` | modified |
| `engine-claude` | `The package internal/engine/claude is the adapter of the Claude Code CLI` | modified |
| `engine-claude` | `The package internal/engine/process is what the adapters of a runtime share` | modified |
| `engine-claude` | `The interface process.Runtime and the frame Kept` | modified |
| `engine-claude` | `A started runtime` | modified |
| `engine-claude` | `A stopped runtime logs nothing later` | modified, its first scenario reversed |
| `engine-claude` | `The package internal/engine/transcript is the text of a history` | modified |
| `engine-claude` | `The doubles of processtest` | modified |
| `engine-claude` | `The configuration of engine-claude` | removed, replaced |
| `engine-isolation` | `The service EngineService` | removed, replaced |
| `engine-isolation` | `The Antigravity runtime is started with three variables` | removed, replaced |
| `engine-isolation` | `The client and the server of the remote engine` | modified |
| `engine-isolation` | `The Antigravity engine runs the Antigravity CLI` | modified |
| `engine-isolation` | `The Antigravity engine names Duq's MCP server in every session request` | modified |
| `engine-isolation` | `The Antigravity engine allows only the tools Duq offers` | modified |
| `engine-isolation` | `The Antigravity engine names the failures of the runtime` | modified |
| `engine-isolation` | `engine-isolation is built of these packages` | modified |
| `engine-isolation` | `The package internal/engine/remote carries the engine port over gRPC` | modified |
| `engine-isolation` | `The package internal/engine/antigravity is the adapter of the Antigravity CLI` | modified |

`claude-token-question` is merged and not archived: this change modifies none of its requirements and writes the
Claude adapter's package from its code. `structure-core` adds to `architecture` the scenario
`Pipeline: A kept sign-in that cannot be read names the engine's directory`; this change keeps it true by less code
and does not touch its requirement. The other requirements this change modifies or removes are in `openspec/specs/`
and in no open delta.

Requirements and scenarios removed or rewritten because they pinned a shape this change removes, not what is
observed:

- `Pipeline: A named failure of the engine keeps its name` (`engine-isolation`) and
  `Pipeline: Every error of the port crosses the engine service` (`architecture`): a failure keeps its text.
- `Pipeline: A step that offers an empty list of tools still offers tools` (`engine-isolation`): removed with
  `offers_tools`.
- `Pipeline: Stop returns though a child holds standard error` (`engine-claude`): the same title, the opposite
  outcome, the child is gone.
- `Pipeline: The Claude CLI is started with the PATH of its configuration` (`engine-claude`) and
  `Pipeline: The runtime's command holds three variables` (`engine-isolation`): removed; the running process is read
  on production instead.
- `Pipeline: Native engine executes tool calls through the request's provider and sums usage` (`engine-native`):
  removed; the suite of the contract shows the tool call and the usage of the last call.

## What is stored

Nothing new, and one thing less. No table, no row and no secret is added or changed. The Antigravity agent file
`.gemini/config/agents/duq.md` of the engine's directory no longer holds the address and the bearer value of the
bridge. The journal keeps what it kept: `model.replied` with the reply's message, usage and session; only the
numbers of a turn with tools differ, which are now those of its last model call.

## What is deliberately absent

- No timer, time limit, retry, cache, queue, table, flag or variable is added. `exec.Cmd.WaitDelay`, which bounds a
  wait by a duration, is not used: the group's kill ends the pipes by an event.
- No variable sets the bound of a gRPC message: gRPC's default is stated, not changed.
- The native adapter's tool loop stays in the adapter, and its client of the provider stays written by hand.
- The sign-in commands of the CLIs, which run on the owner's terminal, are not started as groups of their own: a
  group of its own would take them out of the terminal's foreground.
- The check of arguments that are not JSON on the provider's side (`internal/toolschema`, `internal/discovery`) is
  not touched: those files belong to another change. The port states the rule once: arguments a model wrote that are
  not JSON never reach `Request.Tools.Call`.
- The reasoning of a step, the restart of a runtime for other tools and the token a kept Claude process runs with
  are not changed.
- No fallback: where a fact of production decides a requirement (see `design.md`, "Facts of production"), the fact
  is read first and the delta is corrected before code, not branched over.

## Impact

Code: `internal/engine` and every package below it, `proto/duq/engine`, `internal/gen` (generated),
`cmd/duq/engine.go`, `cmd/duq/login.go`, `test/integration/process_test.go`, and, for the new package and the moved
function only, `.golangci.yaml`, `AGENTS.md` and `docs/architecture.md`. No file of `internal/agent`, of a channel,
of the connectors, of the installer or of the pipeline is touched.

The owner observes: a turn in which the model reaches for a tool Duq did not offer is answered instead of failing;
an answer on Antigravity no longer begins with what the model said before it used a tool; the context is compacted
when it really is at its limit; `Turn failed: the engine reported no usage. The Antigravity CLI said: …` in place of
`Turn failed: the Antigravity CLI failed: …`.
