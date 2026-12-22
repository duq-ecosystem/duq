## Why

A bug: the code does not keep a requirement in force. `engine-native` (added by `ports-state-promises`) says:

> The provider of a request, `engine.Request.Tools`, SHALL be given the tool calls of a step one after the other, in
> the order the model made them, and never two at once: the agent names the approvals of a step by that order.

The adapters of a vendor's runtime break it. A runtime's CLI makes its tool calls as MCP requests to the bridge
(`internal/engine/mcpbridge`), and the handler of a request calls the step's provider holding nothing: two requests
the CLI makes at once reach `Request.Tools` at once. The suite `enginetest.Contract` does not see it, because the
CLI of the adapters' tests makes its calls one after the other (the risk `ports-state-promises` wrote down).

The origin is the bridge: it is the one place where the calls of a runtime enter Duq, and it has no rule for two of
them. What stands behind it was built for calls that overlap instead: the provider `duq engine` gives the adapter,
the remote server's, keeps a table of the calls in flight by identifier, and the remote client is what finally puts
them in a row. `ports-state-promises` left that as it was ("No change of how the bridge of a vendor's runtime calls
the provider"); this change takes that sentence back.

## What Changes

- The bridge gives the provider of a step one call at a time: a call waits until every call of the step made before
  it has returned. No new requirement: it is the one quoted above.
- The remote server keeps one tool call in flight, not a table of them: the map of the calls by identifier goes. The
  identifier stays on the stream: it tells the result of a call the served step gave up from the result of the call
  in flight, so `a tool result no call waits for` is refused as before. A served engine that makes two calls at once
  breaks the port, and its step now fails with that refusal.
- Two scenarios of `engine-isolation` described a served step that calls two tools at the same time. They now
  describe a step that calls them one after the other. One of them is named by the calls that run at once, so its
  requirement, `The libraries of engine-isolation`, is removed and added under another name with the other scenario;
  no requirement is new.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `engine-isolation`: `The libraries of engine-isolation`, under another name, and the scenario of `The remote
  client runs a step's tool calls one after the other`.

## Requirements of open changes this change builds on

| Capability | Requirement | Latest text in |
|---|---|---|
| `engine-native` | `The tool calls of a step reach the provider one at a time` | `ports-state-promises` (ADDED), not modified here |

The two requirements of `engine-isolation` are written from `openspec/specs/`: no open change modifies either.

## Impact

Code: `internal/engine/mcpbridge/bridge.go` (the turn of a step), `internal/engine/remote/server.go` (one call in
flight). Tests: one added beside the bridge, one of `internal/engine/remote` deleted.

Stored: nothing.

Dependencies: none added, none removed.

Deliberately absent:

- No queue, no timer, no limit on how long a call waits for its turn: it waits for the call before it, as the
  runtime's CLI waits for both.
- No check in the remote server for a second call made while one is in flight, and no lock there: the promise is the
  port's.
- No change of `proto/`: `ToolCall.id` and `ToolResult.id` are used as before.
- No change of the remote client: it reads its stream in one loop and runs a call before it reads the next event.
