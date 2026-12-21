## Context

`internal/connectors` imports `internal/connectors/mcp` (the client of the servers, on the MCP Go SDK and
`golang.org/x/oauth2`) and `internal/connectors/registry` (the client of the MCP Registry). `.golangci.yaml` allows
both imports. The tests of `internal/connectors` build the two real clients on the test's `http.RoundTripper`.

## Goals / Non-Goals

**Goals:** the connectors depend on what they declare; the two clients depend on the connectors.

**Non-Goals:** a change of behaviour, of a text, of what is stored; a test double of the two ports.

## Decisions

### D-1. The ports and their values

`internal/connectors` declares, in a file `ports.go`:

- `Servers`: `Tools(ctx, Server) ([]Definition, error)`, `Call(ctx, Server, tool string, arguments json.RawMessage)
  (tools.Result, error)`, `SignIn(ctx, Server, Fetch) ([]Definition, error)`: the three methods `*mcp.Client` has
  today, unchanged in meaning.
- `Registry`: `Search(ctx, words string) ([]Entry, error)`, `Get(ctx, name string) (Entry, error)`: the two methods
  `*registry.Client` has today.
- the values, moved as they are with their comments: `Server`, `Definition`, `OAuth`, `Authorization`, `Fetch`,
  `ClientMetadata`, the errors `ErrUnauthorized` and `ErrTooLarge` (from `mcp`); `Entry`, `Header` (from `registry`;
  the alias `connectors.Header` becomes the type).

`NewManager` takes `Servers` and `Registry` in place of the two pointers. Nothing else of its signature changes.

### D-2. The kept sign-in is opaque

`mcp.Grant` names `oauth2.AuthStyle` and `*oauth2.Token`, and `golang.org/x/oauth2` is used only in
`internal/connectors/mcp`. `internal/connectors` reads no field of a grant. So in `connectors.OAuth` the grant is
`json.RawMessage`: `Grant json.RawMessage` (empty: none kept), `Keep func(context.Context, json.RawMessage) error`,
`Kept func(context.Context) (json.RawMessage, error)`. `mcp.Grant` stays in `mcp`, not exported further than the
package needs, and the client marshals and unmarshals it with `encoding/json` at the three places it meets the
value. The vault writes the bytes it is given and reads them back; the row `oauth/<name>` is the same JSON object.
A grant that does not unmarshal is an error of the call, as an unreadable row is today.

### D-3. The direction of the imports

`internal/connectors/mcp` and `internal/connectors/registry` import `internal/connectors`. In `.golangci.yaml`:
the rule `connectors` loses the two packages from its allowed imports; the rules `connectors-mcp` and
`connectors-registry` gain `internal/connectors`; a rule refuses an import of either client anywhere but `cmd/duq`
(the files of tests excepted, as the other rules of this kind do). `cmd/duq/core.go` builds the two clients and
gives them to `NewManager`, as it does today.

### D-4. The tests

No assertion changes. A test of `internal/connectors` in the package `connectors` that names a type of a client
names the moved type; a test that builds a client and is in the package `connectors` moves to the package
`connectors_test` (an import cycle otherwise), using `export_test.go` for what it reaches inside. The tests of `mcp`
and `registry` name the moved types.

## Risks / Trade-offs

- The stored sign-in must keep its form → a unit test in `internal/connectors/mcp` asserts the JSON of a kept grant
  against the literal object stored today, written before the change of D-2 and green before and after.
- More lines for the two interfaces → the count of working code is reported before and after.
