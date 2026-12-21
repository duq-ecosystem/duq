## Why

A review of the meaning of every function, each finding checked again against the code and the libraries' sources,
found places where Duq tells a failure as something it is not, or lets one failure become another: a second address
of a host is taken for the connected one; a failure of the core is told as the server's; a successful call is told
as failed; a removed connector leaves its secrets to the next one of its name; a late error of one step fails the
next; a long line of a runtime's standard error breaks the runtime.

## What Changes

- A server given by its https address is named as a server of the registry is: a name a kept connector holds at
  another address is not taken again. A connection whose name is kept at another address is refused with a text, not
  answered as the kept one.
- The manager returns a failure of the core as an error everywhere: at a refresh, and when it asks whether a name is
  taken. Only a server's failure is told as text.
- A session's work that succeeded is the result of the session; a failure of its close is logged.
- A connector is removed by forgetting its secrets first, then its row.
- A sign-in ended by the removal of its connector tells nothing and drops nothing.
- A result of a server's tool is cut at a rune boundary.
- The first error of a step's tools is kept on the step, taken with its parts in one take; an error that arrives
  after its step ended is logged.
- A runtime's standard error is read without a bound on a line's length.
- The Antigravity adapter names the engine's exit only for an error of the connection, and names an exit without an
  error as such. The native adapter calls a tool with the arguments it checked and journals.
- The Claude sign-in starts the CLI only after everything it needs is made, and kills and waits for it on every
  return.
- The discovery answers a call of a tool whose schema it cannot read with an error result, without calling the tool,
  and scores such a tool at a search by its name and description only.
- Removed with their causes: the second read of a connector at a connection, the boolean of `prepareTools`, the dead
  condition of `check`, the method `catalogue.search`, the repeated build of the managing tools, the name `ended`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `external-connectors`: a failure is told as what it is; a second address of a host is another server.
- `engine-isolation`: a failure of a step stays in its step; a runtime's standard error has no bound of a line.
- `tool-discovery`: a tool whose schema Duq cannot read is not called.

## Impact

Code: `internal/connectors/manager`, `internal/connectors/mcp`, `internal/engine/mcpbridge`,
`internal/engine/process`, `internal/engine/antigravity`, `internal/engine/native`, `internal/engine/claude`,
`internal/discovery`, the call of `mcp.New` in `cmd/duq/core.go`. Stored: nothing new. Dependencies: none. Absent on purpose, each the subject of a later change:
the wait of the engine's server for its handlers and the locks of an adapter's close (`cmd/duq/engine.go`, which
another change edits now); the address classes the dialer refuses; an answer that renders to nothing in Telegram; the
one check of a tool's arguments; the flag of a 401 on the transport and the four names `allowsTool` accepts, which
need the real runtimes to decide.
