## Context

The tools reach an engine through three wrappers, built in `cmd/duq`: the discovery over the gate's view of a step
over the provider of the connectors' manager. `tools.Provider` had `List` and `Call(name)`, and every wrapper
implemented `Call(name)` by listing what it wraps and finding the name there, then calling what it wraps by the name
again.

## Structure

| Package | Change |
|---|---|
| `internal/tools` | `Tool.Call`; `ProviderFunc`, the provider of a function that lists, whose `Call` is the one lookup of a name. `Provider` keeps `List` and `Call` |
| `internal/tools/toolstest` | `Memory.List` gives each tool the `Call` that records and runs its handler; `Memory.Call` is `ProviderFunc(m.List).Call`. The contract gains the case that every listed tool carries its `Call` |
| `internal/approval` | `ForTurn` returns a `ProviderFunc`: the tools of the wrapped provider, each with the call that passes the gate. `ExecuteApproved` is `Call` of the wrapped provider, unchanged. `turnView` is deleted |
| `internal/discovery` | `Of` returns a `ProviderFunc`: the tools that are not deferred as they are, then the three tools, whose calls hold the deferred tools of that list. `Provider` and its `Call` are deleted |
| `internal/connectors/manager` | `NewProvider` returns a `ProviderFunc`: the managing tools, built once with their calls and cards, then the tools of the servers from one read of the store, each with the call of its connector and its tool. `Provider`, `managing`, `serverTool`, `index`, `managed` are deleted; `Manager.call` takes the connector and the tool |
| `internal/engine/remote` | `remoteTools` is a function that returns a `ProviderFunc` of the tools a request lists, each called over the stream under its name |
| `internal/connectors` | `Failure` holds `Refused` and `Cause`, and `Occurred`, whether it is a failure; `Kind` and its values are deleted |
| `internal/connectors/mcp` | The client notes a refusal or not; an exchange with no answer and one with an answer are noted alike |
| `internal/connectors/connectorstest` | The servers in memory and the contract follow `Failure`; `Down`, the address the contract reaches no server at |

Dependencies do not change: `internal/approval` and `internal/discovery` import `internal/tools`;
`internal/connectors/manager` imports `internal/connectors` and `internal/tools`. No library is added.

## Decisions

- **D-1 One lookup.** `ProviderFunc.Call` lists, finds the name, and runs the tool's `Call`; a name that is not
  listed is `tools.UnknownTool`. No other working code finds a tool of a provider by its name. The discovery finds
  the deferred tool that the arguments of `tool_call` and `tool_describe` name: that is a name inside a call's
  arguments, looked up in the list the call's own tool was built from, without another list.
- **D-2 A wrapper wraps the call.** A wrapper lists what it wraps once and returns tools whose `Call` holds the
  wrapped tool: the gate's call compacts the arguments and either records the call or runs the wrapped `Call`; the
  discovery's `tool_call` checks the arguments and runs the found tool's `Call`, which is the gate's. So the path of
  one call of a server's tool is: the engine calls `Request.Tools.Call`, which lists once (one read of the
  connectors), and the calls of the discovery, of the gate and of the manager follow without a lookup.
- **D-3 The approved call.** `ExecuteApproved` calls the wrapped provider by the name of the `Pending`, which is
  the same lookup, on the provider under the gate: it lists the tools as they are when the owner approves, also
  after a restart, and runs the tool's own `Call` with the frozen arguments.
- **D-4 `Provider` stays an interface.** The engines and their tests are given a `tools.Provider` and call its
  `Call` by a name; they do not change. `ProviderFunc` is how a provider is made, as `http.HandlerFunc` is for
  `http.Handler`.
- **D-5 A deferred tool has no name of its own.** The discovery does not list it, so `Call` of its name is the
  unknown tool's result. The engines already answer so: the native adapter refuses a name it did not offer, and the
  MCP bridge registers the listed tools only.
- **D-6 A failure is refused or not.** `Failure{Refused, Cause}`; the zero value is none, and `Occurred` says so.
  The contract of `Servers` keeps its three servers: one that answers 401 (`Refused`), one that answers with an
  error of its own and one that cannot be reached, at `connectorstest.Down` (both not `Refused`).

## Risks

- A provider made otherwise than by `ProviderFunc` could list a tool without its `Call`: the contract suite of
  `toolstest` fails for it.
