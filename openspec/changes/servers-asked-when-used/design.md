# Design: servers-asked-when-used

## Mechanisms

### 1. Schema reading (`internal/toolschema`)
`toolschema.Read(schema json.RawMessage) (properties, required []string, err error)` unmarshals into a
`map[string]json.RawMessage` (rejecting `null`, booleans, arrays, primitives, and invalid JSON), unmarshals into
`jsonschema.Schema`, calls `Resolve(nil)`, and returns the top-level property names and required property names.
Both `manager.unreadable` and `discovery.search` call `toolschema.Read`.

### 2. List-change capability (`internal/connectors/mcp`, `internal/connectors/manager`)
After `client.Connect`, `internal/connectors/mcp` inspects `session.InitializeResult()`:
- `Capabilities.Tools.ListChanged == false` -> `Changed()` returns `nil`.
- `ProtocolVersion >= "2026-07-28"` -> `Changed()` returns a live channel (SDK opens `subscriptions/listen`).
- `stdio` (`s.Package != nil`) or `SSE` -> `Changed()` returns a live channel.
- Streamable HTTP with `ProtocolVersion < "2026-07-28"` -> `Changed()` returns `nil` (`DisableStandaloneSSE` keeps the
  `GET` stream off).

In `internal/connectors/manager/lists.go`, `chosen` treats `held.changed == nil` as not cached for `listing` (re-reads
on each `Read`), while retaining the last `choice` in memory so `Held` can resolve a tool by name without re-reading.

### 3. Lazy groups (`internal/tools`, `internal/approval`, `internal/discovery`, `internal/connectors/manager`)
- `tools.Group{Name string, Held []Tool, Read func(context.Context) ([]Tool, string, error)}`
- `tools.Source` interface: `List(ctx) ([]Tool, error)` and `Groups(ctx) ([]Group, error)`.
- `tools.GroupOf(name)` splits up to the first `_`, matching `manager.toolName`.
- `tools.Find(ctx, groups, name)` finds the group of `name`, checks `Held`, and otherwise calls `Read` of that group
  alone; returns the tool, a refusal string, or `ErrUnknownTool`.
- `approval.NewGate(source tools.Source)` wraps `List`, `Held`, and `Read` through the gate; `ForTurn` returns a
  `tools.Source`; `ExecuteApproved` calls `tools.Find` on the groups.
- `discovery.Of(source tools.Source) tools.Provider` reads `List` and `Groups` without calling any `Read`.
  `tool_search` accepts optional `server` and reads targeted or all groups concurrently with goroutines/`sync.WaitGroup`.
- `manager.List` reads all connected servers concurrently with goroutines/`sync.WaitGroup`.
