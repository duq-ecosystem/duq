## Context

`connector_tools` held, for every tool of a server, its position, name, description, input schema and state. A
connection and a manual refresh read the server and replaced the rows; every step of a turn read the rows and
resolved every schema again. The state was the owner's; the rest was a copy of the server's answer, bounded by two
variables because it was stored.

The client of the servers opens one session of the MCP Go SDK per request, lists or calls, and closes it.

What the SDK `github.com/modelcontextprotocol/go-sdk` v1.9.1 offers for `notifications/tools/list_changed`, read in
its source (`mcp/client.go`, `mcp/streamable.go`, `mcp/streamable_client.go`, `mcp/cache.go`):

- `ClientOptions.ToolListChangedHandler` is called for the notification, in whatever stream it arrives.
- Revision 2026-07-28: `Client.Connect` asks `server/discover`, and when the handler is set and the server declares
  `capabilities.tools.listChanged`, it starts `subscriptions/listen` on a goroutine of its own, on a context that
  `ClientSession.Close` ends. The notification arrives in that stream. The end of the stream is reported to nobody
  (`awaitSubscriptionsListen` drops the error), and the SDK does not open it again.
- Earlier revisions: the notification arrives on the standalone `GET` stream, which the SDK opens inside `Connect`
  on the connection's own context, detached from the caller's; Duq turns it off
  (`StreamableClientTransport.DisableStandaloneSSE`).
- `ClientSession.Tools` reads every page; it takes an empty cursor for the end of the list, which the standard
  forbids. That is the SDK's and is not changed here.

## Structure

| Package | Change |
|---|---|
| `internal/connectors` | `Servers.Tools` returns a `Listing`: the definitions, `Changed`, a channel closed when the server said the list changed, and `Close`, which ends the hearing. A second port, `Decisions`, has `SetConnected` and `SetState`, since `Store` has the five methods a port may have (`A-4`); `List` returns each connector with the owner's decisions, `Listed.States`. `ToolStore`, `Tool` and `ReplaceTools` are deleted |
| `internal/connectors/mcp` | `Tools` gives the SDK's client a `ToolListChangedHandler` that closes `Changed`, and leaves open the session in which the SDK listens; any other session is closed as before |
| `internal/connectors/manager` | `lists`, the held listings by the connector's identity; `Manager.listing`, the one reader of a kept connector's tools; `offered`, the one choice of the tools Duq offers of a list; `Manager.Close`. `Refresh`, `keepTools`, `keptTools`, `leftOut`, `choose`, `merged`, `unchanged`, `named`, `names`, `wordRefresh`, `toolRefresh` and `Config.Tools` are deleted |
| `internal/connectors/postgres` | The store on the new tables; `ReplaceTools` and `Tools` are deleted |
| `internal/connectors/connectorstest` | The store and the servers in memory and both contract suites follow the ports; `Servers.Change` has the server at an address say that its list changed |
| `internal/migrations` | `0007_connectors_anew.sql` |
| `cmd/duq` | `ConnectorsConfig` without `ToolsLimit`; the database gives one store of connectors; the core closes the manager when it ends |

`internal/discovery`, `internal/approval` and `internal/tools` do not change. The import rules of `.golangci.yaml`
do not change. No library is added: the notification is heard by the SDK Duq already speaks MCP with.

## Decisions

- **D-1 One reader, one holder.** `Manager.listing(ctx, connector)` returns the tools Duq offers of the server of a
  kept connector: the held ones, or, when none is held or the held list's `Changed` is closed, the ones it reads
  then by `Servers.Tools`, chooses by `offered` and holds. The step of a turn (`served`), `List`, `SetTools` with
  its card, and the connection of a connected server all read through it. The held listings are a map by the
  connector's identity under a mutex that is not held while a server is asked. A listing that replaces a held one,
  and a held one whose connector is removed, is closed. Two readers at once both ask the server; the later one's
  listing stays and the other is closed.
- **D-2 When a server is asked again.** By the rule of D-1 and nothing else: a list that is not held is read by
  the next reader. So a server that did not answer, at the first use after a start or at any other, is asked again
  at the next use, each time within `DUQ_CONNECTORS_TIMEOUT`. There is no timer, no count and no memory of a
  failure. The cost is stated in Risks.
- **D-3 The start.** Nothing is read at the start: the memory is empty, and the first use reads. `Manager.Start`
  keeps its one work, the sign-ins a core before it left under way.
- **D-4 The notification.** `mcp.Client.Tools` builds the SDK's client with a `ToolListChangedHandler` that closes
  the listing's `Changed` once. After the list is read it closes the session unless the SDK listens in it: the
  server answered `server/discover` with the revision 2026-07-28 and declares `tools.listChanged`, the condition of
  `Client.Connect`. `Close` of a listing closes that session. The time of the listing bounds the reading; the
  stream lives past it on the SDK's own context. A response of the stream is bounded by
  `DUQ_CONNECTORS_BODY_LIMIT` as every response is.
- **D-5 A failed listing.** In a step, the tools of that server are absent and the step goes on with the others;
  an error of the core (the store, the store of secrets) fails the step as before. `List` writes
  `, did not answer: <cause>` on the connector's line. `SetTools` and its card answer
  `<title> did not answer: <cause>`. A connection of a connected server answers the same, or, for a failure that
  is `Refused`, begins the sign-in again by `begin`, as the call of a tool does: without it a server that signed
  Duq out while no list was held could not be signed in to again.
- **D-6 The owner's decisions.** `Decisions.SetState` keeps the state for every name it is given, the row written or
  replaced. `Store.List` returns each connector with its decisions by the tool's name. A listed tool without a
  decision is `asks`. A decision is never deleted but with its connector. `SetTools` names only tools the server
  lists: another name is answered `<title> has no tool <name>.`, and no name means every tool of the list.
- **D-7 Connected.** `connectors.connected_at` still says that the connection was finished; `Decisions.SetConnected`
  sets it and empties the link of the sign-in, the part of `ReplaceTools` that was not about tools. Only a
  connected connector's server is listed for the model.
- **D-8 The first listing of a connection.** A connection reads the list before the connector is kept, so that a
  server that fails keeps no connector; that listing is closed at once and is not held, and the sign-in returns the
  definitions of its own session. Both serve the text of the connection only. The first use after the connection
  reads the list through `listing`, which is the one way into the memory.
- **D-9 `offered`.** In the server's order, a definition is dropped when its name for the model is longer than 64
  characters or equals an earlier one's, when its name holds a NUL character, which Postgres cannot keep as the
  name of a decision, or when its input schema is not one Duq resolves. It is applied where a list is read, once;
  a held list is not resolved again at every step. A description or a schema is not checked for NUL or UTF-8:
  neither is stored.
- **D-10 The approved call.** `Gate.ExecuteApproved` calls the provider by the name the journal holds; the
  provider lists, which reads the server's list when none is held, also after a restart. A server that does not
  answer then offers no tool, and the result is `unknown tool "<name>"`.
- **D-11 The migration.** `0007_connectors_anew.sql`, one step: `DROP TABLE connector_tools`, `DROP TABLE
  connectors`, `CREATE TABLE` of both in the form of the spec delta, and
  `DELETE FROM secrets WHERE split_part(name, '/', 1) IN ('connector', 'oauth')`. `connector_tools.connector`
  references `connectors (id)`: a decision is of an identity. The migration 6 stays as history: goose applies the
  versions in order, and a new database passes through it with no connector.
- **D-12 The reserved names.** `refresh` is a connector's name like any other: `/connectors refresh free` sets
  every tool of the connector `refresh`. `connectors` and `remove` stay reserved.
- **D-13 The end of the core.** `Manager.Close` closes every held listing; the core calls it where it closes the
  sign-ins.

## Risks

- A server that accepts the connection and never answers costs every reading of its list the whole
  `DUQ_CONNECTORS_TIMEOUT`, and a list is read at every step and every call of a turn while it is not held. Before
  this change such a server cost nothing until its tool was called. A server that refuses the connection or
  answers with an error costs one exchange. The owner sees the cause in `/connectors` and removes the server.
- A server of a revision before 2026-07-28, and one whose stream ended, is read again only after a start.
- The first use after a connection lists the server a second time.
- The SDK's own server hears in the revision 2026-07-28 only when it keeps no session (`Stateless`); a server that
  keeps sessions answers an earlier revision and is read again only after a start.
- The card of `connectors_set_tools` reads the connector and then its list: a connector removed between the two has
  a card, and the approved call answers that it is not connected.
- A list read for a connector that is removed while it is read is held until the core ends.
