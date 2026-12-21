## Context

The working code is about 12 200 lines. The items below were found by reading it whole and each was checked against
the code. The count of working code is taken by:

`git ls-files '*.go' | grep -vE '_test\.go$|^internal/gen/|^test/' | xargs cat | grep -vcE '^\s*(//.*)?$'`

## Goals / Non-Goals

Goal: every item below done, the count at least 300 lines lower, no behaviour changed. Non-goal: any item not listed.

## Decisions

### D-1. The engines

1. `engine.Message(thought bool, reasoning, text string) dialog.Message`: a reasoning part when `thought`, then a text
   part when `text` is not empty. `written.message` of `native/wire.go`, `call.message` of `antigravity/runtime.go`
   and `progress.message` of `claude/process.go` call it; the first two pass `reasoning != ""` as `thought`.
2. `transcript`: `formatHistoryMessage` and `writeToolPart` become one loop with a `switch` on the part's type; the
   output is the same byte for byte.
3. `remote`: the checks `len(x) > 0` before `json.RawMessage(x)` leave; `cloneTools` and the checks of `ctx.Err()`
   in the remote tools leave, when the tests stay green without them.
4. `native/wire.go`: `toolCallDelta` embeds `toolCall` and adds `Index`; `streamOptions` becomes an anonymous struct.
5. `dialog.Message` gains the method that tells whether it holds a tool part; `native` and `transcript` use it; `native` keeps its check of the
   assistant's role in front of it.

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

### D-6. What the parts share, by one type each

Found by reading every file of the working code. Each item replaces copies by one declaration.

1. `engine.Kept[P interface{ Stop() error }]` in `internal/engine/process.go`: the kept runtime of an adapter of a
   vendor's CLI. `Get() (P, bool)`, `Set(P)`, `Stop() error` (stops and forgets the kept one; nil without one),
   `Close() error` (marks closed, then `Stop`), `Closed() bool`; `engine.ErrClosed` is the one error of a closed
   engine. `claude.Engine` and `antigravity.Engine` hold it in place of their fields `proc`/`rt` and `closed`, of
   their methods `stop` and of their own `errClosed`. `engine.Timed` takes a function `stop func() error` and joins
   its error to `ErrTimeout`; the two adapters lose that branch.
2. `mcpbridge.Bridge.Taken() ([]dialog.Part, error)`: the parts of the step and the first error of the provider;
   the two adapters call it in place of `TakeParts` followed by `Err`.
3. `dialog.TextMessage(role, text) dialog.Message`: the message of one text part; every place that writes that literal in
   the working code calls it.
4. `internal/agent`: one generic function `decode[T any](e journal.Event) (T, error)`; every handler of the fold
   that begins by unmarshalling the event's data calls it.
5. `tools.Tool.Schema() json.RawMessage`: the input schema, or `EmptySchema` when the tool names none; `native`,
   `mcpbridge` and `discovery` call it.
6. `internal/connectors`: one method of the manager returns a kept connector or the text told for an unknown one;
   `Key`, `SetTools`, `Refresh` and `Remove` call it. The vault reads and writes a JSON secret by one generic pair
   of functions; `keys` and `grant` use them.
7. A new package `internal/atomicfile` with one function `Write(path string, data []byte, mode fs.FileMode) error`:
   a temporary file beside the path, written, given the mode, closed and renamed over the path, removed on a
   failure. `install.replace` (0600), `credentials/file.Save` (0600) and the unit file of `duq-node install` (0644) call
   it; `fill`, `replaceWith` and their copies leave. The rules of `.golangci.yaml` that list what `cmd/duq-node`
   and `internal/install` import gain `internal/atomicfile`, and `AGENTS.md` gains its row. This item replaces D-3.5.
8. `internal/environment`: a field tagged `positive:"true"` is refused by `Parse` when it is not above zero, with
   the text `<variable>: not above zero: <value>`, the first such field in the order of the struct. The checks of
   that text in `cmd/duq/core.go` (`limits`, `ConnectorsConfig.check`, `DUQ_ENGINE_TIMEOUT`) and in
   `telegram.readVariables` leave; the check of `DUQ_CONTEXT_KEEP_TURNS` stays as it is.
9. `nodes.ValidKey(key string) bool`: the one check of the form of a node's key; `cmd/duq/node.go` and
   `cmd/duq-node/node.go` call it and keep their own texts.
10. `cmd/duq`: one function reads the standard input as one line without its newline (`keepCredential`,
    `keepNodeKey`); `listen` opens its three listeners by one loop over the variable's name and the address;
    `server.run` waits for the failure of any of the three servers on one channel.

### D-4. An item that does not hold

An item that would change a text, a JSON key, an exit status or a scenario of `openspec/specs/`, or that the linter's
import rules forbid, is left as it is and named in the report with its reason.

### D-5. The tests

`engine.Message` gets the unit test of the scenario below. A test of a removed function leaves with it. Every other
test stays as it is and stays green: it is the proof that nothing changed.

## Risks / Trade-offs

A JSON key that changes silently would lose a pending approval at the deployment. The tests of the fold of the
journal read the events by their keys, and D-2.1 keeps them.

## Migration Plan

None.

## Open Questions

None.
