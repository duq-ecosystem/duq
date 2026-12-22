## Context

The four capabilities of the connectors (`external-connectors`, `connector-hardening`, `connector-sign-in`,
`tool-discovery`) live in seven packages. Their specs stated behaviour only. This change adds the structure as
requirements and re-reads every requirement against the code as it is on `master` and as the changes in flight
leave it: `connector-rules` (owner of these packages), `argument-check` (`internal/toolschema`), `secret-names`
(the names of the secrets), `agent-runner` (`api.SignIns.Refuse`), `linter-cover` (one strict list per package).
`honest-failures`, merged and not yet archived, adds three requirements to `external-connectors` and
`tool-discovery`; this change repeats none of their scenarios and refers to them by name.

## Structure

| Package | One duty | Imports besides the standard library | Imported only by |
|---|---|---|---|
| `internal/connectors` | The ports `Store`, `ToolStore`, `Servers`, `Registry`, `Grants`, their values and errors, `ClientDocument` and the two public paths | `internal/tools` | the packages below, `internal/api`, `cmd/duq` |
| `internal/connectors/manager` | The application: actions, catalogue, vault, provider of the tools, commands, sign-ins under way | `internal/connectors`, `internal/command`, `internal/secrets`, `internal/tools`, `internal/toolschema` | `cmd/duq` |
| `internal/connectors/mcp` | The client of the servers, the port `Servers`, on the MCP Go SDK | `internal/connectors`, `internal/tools`, `internal/version`, `github.com/modelcontextprotocol/go-sdk`, `golang.org/x/oauth2` | `cmd/duq` |
| `internal/connectors/registry` | The client of the MCP Registry, the port `Registry` | `internal/connectors` | `cmd/duq` |
| `internal/connectors/postgres` | The ports `Store` and `ToolStore` in the tables `connectors` and `connector_tools` | `internal/connectors`, `github.com/jackc/pgx/v5` | `cmd/duq`, `test/integration` (its tests are the contract suite) |
| `internal/connectors/connectorstest` | The contract of the two stores; the stores, the servers and the registry in memory | `internal/connectors`, `internal/tools` | test files |
| `internal/discovery` | The wrapper of a `tools.Provider` that gives the deferred tools by a search, a description and a call | `internal/tools`, `internal/toolschema` | `cmd/duq` |

The client's sign-in tests run the scenarios of `connector-sign-in` against an authorization server of the test, and
the client's other tests use an MCP server of the SDK in the test's process (`server_test.go`).

Dependencies point one way: `manager`, `mcp`, `registry`, `postgres` and `connectorstest` import
`internal/connectors`, and none of them imports another. `internal/discovery` imports none of them: it knows a
deferred tool, not a connector. `internal/toolschema` (new in `argument-check`: the standard library and
`github.com/google/jsonschema-go`, imported only by `internal/discovery` and `internal/connectors/manager`) is not
a package of this group.

Ports, each a requirement of the delta: `connectors.Store`, `connectors.ToolStore`, `connectors.Servers`,
`connectors.Registry`, `connectors.Grants`; `manager.SignIns` gives
`internal/api` its `Authorize` and `Refuse`. Stored: the tables `connectors` and `connector_tools` (migration
`0002_connectors.sql`), the secrets `connector/<name>` and `oauth/<name>`; the discovery and the hardening store
nothing. Configuration: `DUQ_MCP_REGISTRY_URL`, `DUQ_CONNECTORS_SEARCH_LIMIT`, `DUQ_CONNECTORS_TIMEOUT`,
`DUQ_CONNECTORS_SIGNIN_TIMEOUT`, `DUQ_CONNECTORS_TOOLS_LIMIT`, `DUQ_CONNECTORS_TEXT_LIMIT`,
`DUQ_CONNECTORS_RESULT_LIMIT`, `DUQ_CONNECTORS_BODY_LIMIT`, `DUQ_PUBLIC_URL`, `DUQ_PUBLIC_ADDR`,
`DUQ_TOOLS_SEARCH_LIMIT`, `DUQ_TOOLS_LISTING_LIMIT`, read by `cmd/duq` and given to the packages as values.
Libraries: `github.com/modelcontextprotocol/go-sdk` v1.9.1, `golang.org/x/oauth2` v0.37.0,
`github.com/jackc/pgx/v5` v5.13.0, `github.com/google/jsonschema-go` v0.4.3, and `code.dny.dev/ssrf` v0.3.0 in
`cmd/duq` for the refusal of an address that is not public (`edge-faults`).

## Decisions

- **D-1** A requirement that loses or renames a scenario is REMOVED with its reason and ADDED under new names; a
  requirement whose scenarios all stay is MODIFIED whole. Scenarios verified on production are all kept.
- **D-2** `Header` and `ClientMetadata` keep their JSON names in the port: one declared form serves the column
  `headers`, the shipped list and the frozen arguments of a card for the first, and is the document itself for the
  second; a second declaration would be a second place for one fact. `Connector.Connected` loses its JSON name
  (gap 5).
- **D-3** `ToolStore.ReplaceTools` takes the replacement as a function, `replace`, as `Grants.Renew` does: the
  adapter gives the atomicity, the manager the rule (`keepStates`). This is what `connector-rules` D-1 stopped on
  for want of a lock of a connector; no lock is added.
- **D-4** Order of archiving: after `connector-rules` and `argument-check`, whose deltas modify
  `Duq connects a server the owner asks for in words` and `What a server sends is bounded`; the replacements here
  already hold their texts.
- **D-5** The production scenarios of the discovery name any of `tool_search`, `tool_describe` and `tool_call`:
  on production the model, which reads the servers' tools' names in the description of `tool_search`, called
  `tool_call` (once after `tool_describe`) without a search, and the owner got the answer; Duq does not decide which
  discovery tool the model calls first.

## Gaps the code must close

Each is a difference between the structure stated and the code, with the change in flight that closes it, or
"none".

1. **`ToolStore.ReplaceTools` takes the replacement as a function.** The rule "an unchanged tool keeps its
   state" is written three times: in `postgres.go`, in `connectorstest/store.go` and, for the text, in `text.go`.
   It moves to the manager once, as `keepStates`; both stores run `replace` inside the change that replaces the
   tools. In flight: `connector-rules` D-1, stopped. Closed by: none.
2. **The arguments of a managing tool are checked by `internal/toolschema`.** The hand-written checks of
   `provider.go` (`arguments`, `missing`, `empty`, `decoded`) are deleted; `decode` stays as the call of
   `toolschema.Check` followed by the reading of the arguments into the tool's own type, which every managing tool
   and card needs; `call` of `discovery.go` calls `toolschema.Check`; the strict lists of both packages allow
   `internal/toolschema`, and that of `internal/discovery` no longer `jsonschema-go`. In flight: `argument-check`,
   which lands on the shape of `connector-rules`. Corrected after `argument-check` landed: `decode` was kept as the
   one reader of a managing tool's arguments, not deleted.
3. **The names of the secrets come from `internal/secrets`.** `secretName` and `grantName` of `vault.go` are
   deleted for `secrets.Connector` and `secrets.OAuth`. In flight: `secret-names`.
4. **`SignIns` alone holds a sign-in under way.** It is built with the context of the core's run, so that a
   sign-in ends when the core stops, as `connector-sign-in` requires, in place of `context.WithoutCancel` of a
   turn; `publicURL` is held once, not in `SignIns` and in `vault`; `Manager` reads no field of `SignIns`; how a
   sign-in ends (a connection, or `<title> is signed in.`) is a function given to it, not the flag `again` carried
   through four functions; `Refuse` returns the reason and whether the `state` was known. In flight: `agent-runner` D-14 for
   `Refuse` only. Closed by: none for the rest.
5. **`Connector.Connected` cannot come from JSON.** The frozen arguments of `connectors_connect` and the shipped
   list are read into `Connector` by its JSON names, so either can mark a connector connected. Closed by: none.
6. **`DUQ_CONNECTORS_SEARCH_LIMIT` above 100 stops the core.** `deploy/.env.example` states 1 to 100, the
   registry's limit of a page; `cmd/duq` refuses only what is not above zero. Closed by: none.
7. **The client of the servers reads a content's type by its Go type.** `text` of `mcp/client.go` marshals a
   content and unmarshals it again to learn its type. Closed by: none.
8. **The client of the registry asks through `http.Client`.** `registry.go` calls `RoundTrip` itself and bounds
   the request by a context of its own; `http.Client{Transport, Timeout}` does both. Closed by: none.
9. **The linter's lists say what this change states.** One strict list per package of the table above, and the
   importers as stated. In flight: `linter-cover`, with the allow lists of `argument-check`.

## Left to the owner, not decided here

- The literal bounds the code holds and no variable names: 24 characters of a connector's name, 64 of a tool's
  name for the model and its set of characters, 200 characters of a description on a card, 500 of a description in
  a search (`connector-rules` R-13). The specs now state each number; whether one becomes a variable is the
  owner's word.

## Risks

- `connector-rules` or `argument-check` archived after this change would modify a requirement this change
  removed. Mitigation: D-4.
