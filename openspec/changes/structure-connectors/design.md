## Context

The four capabilities of the connectors (`external-connectors`, `connector-hardening`, `connector-sign-in`,
`tool-discovery`) live in seven packages. Their specs stated behaviour only. This change adds the structure as
requirements and re-reads every requirement against the code as it is on `master` and as the changes in flight
leave it: `connector-rules` (owner of these packages), `argument-check` (`internal/toolschema`), `secret-names`
(the names of the secrets), `agent-runner` (`api.SignIns.Refuse`), `linter-cover` (one strict list per package).
`honest-failures`, merged and not yet archived, adds three requirements to `external-connectors` and
`tool-discovery`; this change repeats none of their scenarios and refers to them by name.

## Structure

Lines are lines of working code: neither blank nor a comment. "Now" is `master` of 21.12.2026.

| Package | One duty | Imports besides the standard library | Imported only by | Working code, now → target | Tests, now → target |
|---|---|---|---|---|---|
| `internal/connectors` | The ports `Store`, `ToolStore`, `Servers`, `Registry`, `Grants`, their values and errors, `ClientDocument` and the two public paths | `internal/tools` | the packages below, `internal/api`, `cmd/duq` | 125 → 136 | 0 → 0 |
| `internal/connectors/manager` | The application: actions, catalogue, vault, provider of the tools, commands, sign-ins under way | `internal/connectors`, `internal/command`, `internal/secrets`, `internal/tools`, `internal/toolschema` | `cmd/duq` | 1 199 → 1 235 | 1 855 → 1 243 |
| `internal/connectors/mcp` | The client of the servers, the port `Servers`, on the MCP Go SDK | `internal/connectors`, `internal/tools`, `internal/version`, `github.com/modelcontextprotocol/go-sdk`, `golang.org/x/oauth2` | `cmd/duq` | 300 → 313 | 503 → 637 |
| `internal/connectors/registry` | The client of the MCP Registry, the port `Registry` | `internal/connectors` | `cmd/duq` | 108 → 110 | 117 → 115 |
| `internal/connectors/postgres` | The ports `Store` and `ToolStore` in the tables `connectors` and `connector_tools` | `internal/connectors`, `github.com/jackc/pgx/v5` | `cmd/duq`, `test/integration` | 114 → 119 | 0 → 0 (its tests are the contract suite, run by `test/integration`) |
| `internal/connectors/connectorstest` | The contract of the two stores; the stores, the servers and the registry in memory | `internal/connectors`, `internal/tools` | test files | — | 313 → 457 |
| `internal/discovery` | The wrapper of a `tools.Provider` that gives the deferred tools by a search, a description and a call | `internal/tools`, `internal/toolschema` | `cmd/duq` | 214 → 199 | 240 → 269 |
| **In all** | | | | **2 060 → 2 112** | **3 028 → 2 721** |

The targets of `internal/connectors`, `manager`, `postgres` and `connectorstest` are the lines on `clean` after review
round 4, not the numbers first set (115, 1 050 and 900, 95, 330): closing the gaps cut less than estimated, and round
4 added what the code lacked — the check of the shipped list in `manager.New`, the refusal of a server with no name,
the cut of a card between words, the transport of an `/sse` address, and their tests. The group's tests are now above
its working code. The targets of `mcp`, `registry` and `discovery` are their lines on `clean` after gaps 2, 7 and 8
were closed, not the numbers first set (275 and 270, 85 and 85, 180 and 180): the type switch of gap 7 names five
kinds of content and refuses any other (sampling), where the marshalling it replaced read the kind from JSON in as
many lines; round 4 added the transport of an `/sse` address, the log of a session's failed close and the fetch of a
sign-in asked once in the client; the registry keeps the JSON of its answer (25 lines) whatever asks it, and its type
`Limit` refuses a search limit above its page of 100 (gap 6); the discovery's listing tells the groups past
`Limits.Listing` by their numbers of tools, and its composite literals name their fields. Their tests are above theirs
because each scenario of the deltas that these packages hold keeps its own test: the client's sign-in
(`signin_test.go`, 280) runs nine tests of `connector-sign-in` against an authorization server of the test, and the
client's other tests (357) need an MCP server of the SDK in the test's process (`server_test.go`, 69).

Dependencies point one way: `manager`, `mcp`, `registry`, `postgres` and `connectorstest` import
`internal/connectors`, and none of them imports another. `internal/discovery` imports none of them: it knows a
deferred tool, not a connector. `internal/toolschema` (new in `argument-check`: the standard library and
`github.com/google/jsonschema-go`, imported only by `internal/discovery` and `internal/connectors/manager`) is not
a package of this group; its lines, 21, are in no number above.

Ports, each a requirement of the delta: `connectors.Store` (4 methods), `connectors.ToolStore` (3),
`connectors.Servers` (3), `connectors.Registry` (2), `connectors.Grants` (2); `manager.SignIns` gives
`internal/api` its `Authorize` and `Refuse`. Stored: the tables `connectors` and `connector_tools` (migration
`0002_connectors.sql`), the secrets `connector/<name>` and `oauth/<name>`; the discovery and the hardening store
nothing. Configuration: `DUQ_MCP_REGISTRY_URL`, `DUQ_CONNECTORS_SEARCH_LIMIT`, `DUQ_CONNECTORS_TIMEOUT`,
`DUQ_CONNECTORS_SIGNIN_TIMEOUT`, `DUQ_CONNECTORS_TOOLS_LIMIT`, `DUQ_CONNECTORS_TEXT_LIMIT`,
`DUQ_CONNECTORS_RESULT_LIMIT`, `DUQ_CONNECTORS_BODY_LIMIT`, `DUQ_PUBLIC_URL`, `DUQ_PUBLIC_ADDR`,
`DUQ_TOOLS_SEARCH_LIMIT`, `DUQ_TOOLS_LISTING_LIMIT`, read by `cmd/duq` and given to the packages as values.
Libraries: `github.com/modelcontextprotocol/go-sdk` v1.9.1, `golang.org/x/oauth2` v0.37.0,
`github.com/jackc/pgx/v5` v5.13.0, `github.com/google/jsonschema-go` v0.4.3, and `code.dny.dev/ssrf` v0.3.0 in
`cmd/duq` for the refusal of an address that is not public (`edge-faults`).

### The budget against the share of 950 lines

The share of this group in the repository's 5 000 lines is 950. The four capabilities do not fit it: the smallest
numbers that can be defended from the code come to 2 112, 1 162 over. No capability is dropped to close the
difference; that is the owner's decision, and the numbers below are what each needs.

| Package or file | Target | What the lines are, and why not fewer |
|---|---|---|
| `internal/connectors` | 136 | Five interfaces, nine value types, five errors, `ClientDocument`. |
| `manager/manager.go` | 374 | Seven actions (search, connect, key, set tools, refresh, remove, list), each with the texts the specs fix word for word; the rule of an address; the choice of the tools kept; the check of the shipped list. |
| `manager/provider.go` | 287 | Six tool definitions whose descriptions and schemas are about 70 lines of text; three cards; the list and the call of the kept tools; a description cut between words. |
| `manager/vault.go` | 120 | The keys and the grant of a connector as two secrets, the headers a server is sent, one renewal at a time. |
| `manager/catalogue.go`, `name.go`, `text.go`, `command.go` | 240 | Where a server is found, what name and transport it takes and whether it can be shipped (125), the texts of a refresh and of the states (50), three commands with five forms (60). |
| `manager/signin.go` | 214 | A sign-in under way: one link for two requests, the time before a link, the time of a sign-in, its end told once, the `state` known once. |
| `mcp/client.go` | 185 | A session per call over two transports, the headers, the bounds of time, result and response, 401 and too-large by name, a failed close logged with the server's host. The content's type read by a type switch (gap 7) names five kinds and refuses any other: it replaced the marshalling, not its lines. |
| `mcp/oauth.go` | 128 | The SDK's handler configured, the form of a grant, a token source that renews through `Grants`, the fetch of a sign-in asked once. |
| `registry/registry.go` | 110 | Two requests and the JSON of the registry's answer (25 lines of struct), ten lines of imports, the type `Limit` that refuses a limit above the page of 100 (gap 6). `http.Client` with its `Timeout` in place of a context and `RoundTrip` (gap 8). |
| `postgres/postgres.go` | 119 | Seven statements. |
| `discovery/discovery.go` | 199 | Three tool definitions, the listing with the numbers of tools of the groups past its limit, the score, the record; composite literals with named fields. `check` is `toolschema.Check`. |

By capability: `external-connectors` 1 571, `connector-sign-in` 342 (and about 75 of its lines in `vault.go` and
the port, counted in `external-connectors`), `tool-discovery` 199, `connector-hardening` none of its own. The
share holds the discovery, the port, the two adapters of the stores and the registry, and a little over half of
the manager.

Tests: the rule "never more than the working code" does not hold for the group (2 721 against 2 112), nor for the
manager (1 243 against 1 235) and the port, whose tests are `connectorstest` — the contract suite and the three
in-memory implementations every other test of the group uses in place of an adapter. Today the tests are 3 028 lines; most
of the cut is `connector-rules` R-12 (the manager's tests on the ports in memory) and the tests of the client of
the servers that show the SDK and not the client.

## Decisions

- **D-1** A requirement that loses or renames a scenario is REMOVED with its reason and ADDED under new names; a
  requirement whose scenarios all stay is MODIFIED whole. Scenarios verified on production are all kept.
- **D-2** The numbers of the budget are the smallest that reading the code defends, not the share. A budget is
  verified where the lines are already stated: in the description of a pull request. No program and no step of
  the pipeline counts lines.
- **D-3** `Header` and `ClientMetadata` keep their JSON names in the port: one declared form serves the column
  `headers`, the shipped list and the frozen arguments of a card for the first, and is the document itself for the
  second; a second declaration would be a second place for one fact. `Connector.Connected` loses its JSON name
  (gap 5).
- **D-4** `ToolStore.ReplaceTools` takes the replacement as a function, `replace`, as `Grants.Renew` does: the
  adapter gives the atomicity, the manager the rule (`keepStates`). This is what `connector-rules` D-1 stopped on
  for want of a lock of a connector; no lock is added.
- **D-5** Order of archiving: after `connector-rules` and `argument-check`, whose deltas modify
  `Duq connects a server the owner asks for in words` and `What a server sends is bounded`; the replacements here
  already hold their texts.

## Gaps the code must close

Each is a difference between the structure stated and the code, with the change in flight that closes it, or
"none".

1. **`ToolStore.ReplaceTools` takes `replace func(present []Tool) []Tool`.** The rule "an unchanged tool keeps its
   state" is written three times: in `postgres.go`, in `connectorstest/store.go` and, for the text, in `text.go`.
   It moves to the manager once, as `keepStates`; both stores run `replace` inside the change that replaces the
   tools. In flight: `connector-rules` D-1, stopped. Closed by: none.
2. **The arguments of a managing tool are checked by `internal/toolschema`.** `decode`, `arguments`, `missing`,
   `empty` and `decoded` of `provider.go` are deleted; `check` of `discovery.go` becomes the call of
   `toolschema.Check`; the strict lists of both packages allow `internal/toolschema`, and that of
   `internal/discovery` no longer `jsonschema-go`. In flight: `argument-check`, which lands on the shape of
   `connector-rules`.
3. **The names of the secrets come from `internal/secrets`.** `secretName` and `grantName` of `vault.go` are
   deleted for `secrets.Connector` and `secrets.OAuth`. In flight: `secret-names`.
4. **`SignIns` alone holds a sign-in under way.** It is built with the context of the core's run, so that a
   sign-in ends when the core stops, as `connector-sign-in` requires, in place of `context.WithoutCancel` of a
   turn; `publicURL` is held once, not in `SignIns` and in `vault`; `Manager` reads no field of `SignIns`; how a
   sign-in ends (a connection, or `<title> is signed in.`) is a function given to it, not the flag `again` carried
   through four functions; `Refuse` returns `(reason string, known bool)`. In flight: `agent-runner` D-14 for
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
10. **Working code within the budget**, package by package as the table states: 2 060 → 2 112. Gaps 1, 2, 3, 4, 7
    and 8 are most of it. In flight: `connector-rules` (to 2 061 by its own count; it moves rules, it does not
    cut).
11. **Tests within the budget**: `manager` 1 855 → 1 243, `mcp` 503 → 637, `registry` 117 → 115, `discovery`
    240 → 269, `connectorstest` 313 → 457. In flight: `connector-rules` R-11 and R-12 (the manager's tests to
    1 182), `dead-weight` (three tests deleted). Closed by: none for `mcp`, `registry` and `discovery`.

## Left to the owner, not decided here

- The literal bounds the code holds and no variable names: 24 characters of a connector's name, 64 of a tool's
  name for the model and its set of characters, 200 characters of a description on a card, 500 of a description in
  a search (`connector-rules` R-13). The specs now state each number; whether one becomes a variable is the
  owner's word.
- The share of 950 lines against the 2 112 the four capabilities need.

## Risks

- `connector-rules` or `argument-check` archived after this change would modify a requirement this change
  removed. Mitigation: D-5.
- A number of the budget proves too small when the gap is closed. Mitigation: the executor stops and reports, as
  `AGENTS.md` states; the number is changed in the spec, not passed over.
