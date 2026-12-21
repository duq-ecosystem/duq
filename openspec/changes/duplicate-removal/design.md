## Context

The working code is about 12 200 lines. The items below were found by reading it whole and each was checked against
the code. The count of working code is taken by:

`git ls-files '*.go' | grep -vE '_test\.go$|^internal/gen/|^test/' | xargs cat | grep -vcE '^\s*(//.*)?$'`

## Goals / Non-Goals

Goal: every item below done, the count at least 150 lines lower, no behaviour changed. Non-goal: any item not listed.

## Decisions

### D-1. The engines

1. `engine.Reply(thought bool, reasoning, text string) dialog.Message`: a reasoning part when `thought`, then a text
   part when `text` is not empty. `written.message` of `native/wire.go`, `call.message` of `antigravity/runtime.go`
   and `progress.message` of `claude/process.go` call it; the first two pass `reasoning != ""` as `thought`.
2. `transcript`: `formatHistoryMessage` and `writeToolPart` become one loop with a `switch` on the part's type; the
   output is the same byte for byte.
3. `remote`: the checks `len(x) > 0` before `json.RawMessage(x)` leave; `cloneTools` and the checks of `ctx.Err()`
   in the remote tools leave, when the tests stay green without them.
4. `native/wire.go`: `toolCallDelta` embeds `toolCall` and adds `Index`; `streamOptions` becomes an anonymous struct.
5. `dialog.Message` gains the method that tells whether it holds a tool part; `native` and `transcript` use it.

### D-2. The agent and the connectors

1. `approval.Pending` gets the JSON tags `id`, `tool`, `description`, `arguments`. `approvalRequestedData` embeds it
   and adds `Channel` and `Address`; `openApproval` embeds `approvalRequestedData`; `decidedApproval` is
   `approval.Pending` and its status. The JSON of `approval.requested` keeps its flat keys.
2. The batch of `runEngineStep` is `slices.Concat`.
3. `agent.Limits` embeds `discovery.Limits` in place of `ToolsSearch` and `ToolsListing`.
4. `connectors.Header` is an alias of `registry.Header`, which takes the JSON tags; the loop that converted one into
   the other leaves.
5. `Featured` embeds `Connector` and adds `Description`, when `featured.json` reads the same.
6. `finish` and `read` of the manager share one function that returns a server's tools.
7. `hostName` leaves; its one caller calls `connectorName`.

### D-3. The programs and Telegram

1. `install`: the type `commandLine` leaves; `deployCommand` returns `*exec.Cmd` and its callers use `runCommand`.
2. `cmd/duq`: one function returns the install directory of the running program (`switch.go`, `deploy.go`), one the
   home directory (`install.go`, `switch.go`).
3. `cmd/duq`: `pair --status`, `login --status` and `credential --status` end by one function
   `exitStatus(ok bool, err error) error`.
4. `cmd/duq`: `parse` and `program.parts` leave; their one caller each does the work.
5. `cmd/duq-node`: `writeUnit` is `os.WriteFile` and `os.Chmod` with the mode 0644; `replaceWith` leaves.
6. `telegram`: `Username` and `ErrTokenRefused` leave into `checkToken`.

### D-4. An item that does not hold

An item that would change a text, a JSON key, an exit status or a scenario of `openspec/specs/`, or that the linter's
import rules forbid, is left as it is and named in the report with its reason.

### D-5. The tests

`engine.Reply` gets the unit test of the scenario below. A test of a removed function leaves with it. Every other
test stays as it is and stays green: it is the proof that nothing changed.

## Risks / Trade-offs

A JSON key that changes silently would lose a pending approval at the deployment. The tests of the fold of the
journal read the events by their keys, and D-2.1 keeps them.

## Migration Plan

None.

## Open Questions

None.
