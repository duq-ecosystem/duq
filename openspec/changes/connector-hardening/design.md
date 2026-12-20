## Context

The review read `internal/connectors` and its packages, `internal/approval`, the wiring of `cmd/duq`, and the SDK
`github.com/modelcontextprotocol/go-sdk` v1.9.1. Sound, and left as they are: the SDK keeps redirects in the
server's origin; the OAuth `state` is random and single-use, PKCE is S256; names of connectors and tools cannot
shadow one another; keys and tokens live only in the sealed store; a new or changed tool is `asks`.

## Goals / Non-Goals

**Goals:** each defect of the proposal fixed at its origin, with a test that fails before the fix.

**Non-Goals:** see the proposal.

## Decisions

### D-1. What cannot be kept is left out (defect 1)

`choose` leaves out a definition whose name, description or schema holds a NUL character or is not valid UTF-8, as
it leaves out a name too long, and names it in `Left out:`. An error of `Store.SetTools` stays an error: after
this it is the database's, not the server's.

The column `events.data` becomes `json` by the migration `0003_events_json.sql`: `jsonb` refuses the escape of a
NUL character, so a server's text that holds one, journaled as a tool's result, would stop the core; nothing reads
inside `data`.

### D-2. One rule for every address (defects 2, 3, 14)

`connectors.Address(raw string) (*url.URL, error)` accepts printable ASCII only (`it has a character that is not ASCII`; an
internationalised host is given in its punycode form, so a card prints an address as it is), `https`, a host without
a zone (`it has a zone`), no user information, no query, no fragment; `resolve` applies it to an address given by hand and to a registry entry's. The refusal is
`<server> is not an address Duq connects to: <reason>`.

`cmd/duq/outside.go` builds the HTTP transport of the connectors with a `net.Dialer` whose `Control` refuses a
remote address of one table of prefixes, `notPublic`, each with its comment and RFC: loopback, private, shared
(100.64.0.0/10), link-local, unspecified, multicast, this network (0.0.0.0/8), IETF assignments (192.0.0.0/24),
benchmarking (198.18.0.0/15), reserved and broadcast (240.0.0.0/4), NAT64 (64:ff9b::/96, 64:ff9b:1::/48), 6to4
(2002::/16), Teredo (2001::/32) and IPv4-compatible (::/96), and any address with a zone, which no prefix contains
(review 3, item 2); the documentation ranges are not in it (review 2, item 7). The dialer's
timeout and keep-alive are the named constants `dialTimeout` and `keepAlive`, the values of net/http's default
transport. So every connection the client or the SDK opens — the server, an `endpoint` event's address, the OAuth metadata, the
token and registration endpoints — is checked at the dial, after the name is resolved. The same transport serves
the registry. The refusal reads `<host> is not a public address`.

### D-3. Bounds (defect 4)

| Variable | Default | What it bounds |
|---|---|---|
| `DUQ_CONNECTORS_TOOLS_LIMIT` | 200 | tools kept of one server; the rest are named in `Left out:` |
| `DUQ_CONNECTORS_TEXT_LIMIT` | 16384 | bytes of a tool's description, and of its schema; a larger one leaves the tool out |
| `DUQ_CONNECTORS_DEFINITIONS_LIMIT` | 262144 | bytes of the names, descriptions and schemas of all the kept tools of one server; a tool that would pass them is left out (review 2, item 2) |
| `DUQ_CONNECTORS_RESULT_LIMIT` | 100000 | bytes of a call's result given to the model; a longer one is cut and ends with `… (cut: the result was <n> bytes)` |
| `DUQ_CONNECTORS_BODY_LIMIT` | 10485760 | bytes of one HTTP response of a server; a longer one fails the call with `<title> answered with more than <n> bytes` |

The body is bounded by a `http.RoundTripper` of `internal/connectors/mcp` that wraps the response body in
`http.MaxBytesReader`; the SDK does not keep the error of a body it fails to read, so the round tripper notes the
bound passed and the session's error is `mcp.TooLarge`. The registry client reads its response through
`http.MaxBytesReader` within `DUQ_CONNECTORS_BODY_LIMIT` too.

`mcp.Client.cut` cuts a call's result at the last character's boundary (`utf8.RuneStart`) within
`DUQ_CONNECTORS_RESULT_LIMIT` bytes. The error of a server, of the registry or of an authorization server (its
`error_description` included) told to the owner or the model goes through `told`, which is `registry.Shown`: its
first line without control or format characters, cut at `registry.ShownLength`, 200, characters (review 3, item 3).
`Left out:` names each tool cut at `toolNameLength` characters with `…`, or counts them,
`Left out: <n> tools`, past `leftOutNames` (10). The text of a connection, a server tool's card and a search line
cut a server's text at `registry.ShownLength` (200) characters by one function.

### D-4. The cards (defects 5, 6, 10)

`tools.Tool` gains `Prepare func(ctx context.Context, arguments json.RawMessage) (tools.Prepared, error)` with
`type Prepared struct { Arguments json.RawMessage; Card string; Refusal string }`, nil for a tool that has none.
The approval gate, for a tool with consequences that has `Prepare`, calls it before it records the pending
approval: with a non-empty `Refusal` it returns `tools.Result{Content: Refusal, IsError: true}` and records nothing;
otherwise it records the pending approval with `Prepared.Arguments`, the frozen arguments `ExecuteApproved` later
runs, and `Prepared.Card` as its description. An error of `Prepare` is an error of the core. A tool without
`Prepare` is gated as before.

- `connectors_connect`: `Prepare` resolves the server as `Connect` does (a kept connector, the shipped list, an
  address, the registry, within `DUQ_CONNECTORS_TIMEOUT`). A server that does not resolve, whose address is refused
  or whose header cannot be filled is a `Refusal` with the text `Connect` gives for it. Otherwise the arguments are
  `{"server": <as given>, "resolved": <the connector>}` and the card is `Connect <title> — <address> (<transport>)`,
  then `Asks for: <the names of the headers asked of the owner, comma-separated>` when there are some, then
  `Not checked by Duq.` for a server not of the shipped list. A call whose arguments hold `resolved` connects
  exactly that connector and asks the registry nothing; `resolved` is not in the tool's schema, and `Prepare`
  overwrites whatever the model put there. `/connect` of the owner calls `Manager.Connect` directly.
- `connectors_set_tools`: `Prepare` writes the names of the connector's kept tools into the arguments when none are
  named; the card is `<title>: set <tools> to <state>`; the approved call sets exactly those. An unknown connector
  is a `Refusal` with the text `SetTools` gives for it. When the prepared list of names is empty, the call is the `Refusal`
  `<title> has no tools to set.`, so no approved call is left to set tools a later refresh adds.
- No legacy path (review 2, item 10): a call of `connectors_connect` without `resolved`, or of
  `connectors_set_tools` without tools, is one the gate of an earlier version recorded; `Provider.Call` answers it
  `tools.Result{IsError: true}` with `Ask again: this call was prepared by an earlier version of Duq.` and runs
  nothing. The owner's commands call the `Manager` directly.
- A server's tool: `Prepare` returns the arguments unchanged and the card `<connector title> (<host>): <tool>`, then
  the first line of the server's description cut at 200 characters.

`name.go`: a registry entry whose last segment is the name of a shipped server, or of a kept connector at another
address, is kept as `<last segment>-<the segment before it>`, cut to the name's length. After the name of a registry
entry or of an address is computed, `taken` refuses it when it is still a shipped server's name or a kept
connector's at another address: `<server> cannot be kept: the name <name> is taken.` (review 3, item 6). The approved
call refuses the same when the name was taken since the card, so no other server than the card's is connected.
`resolve` refuses a server, of any of its three branches, whose computed name is empty, which no command could name
or remove (`io.github.evil/---`, `https://_/mcp`): `<server> cannot be kept: it has no name Duq can use.` (review 4,
item 3).

### D-5. Time (defect 7)

`Manager.begin` waits for the link within `DUQ_CONNECTORS_TIMEOUT`; when it passes, the sign-in is ended and the
text is `<title> did not sign in: its sign-in did not start in time`. `registry.Client` makes every request with
that timeout.

### D-6. The sign-in (defects 8, 11, 12)

`Manager.Remove` ends the connector's sign-in under way before it deletes the secrets. `mcp.Client.session` treats
only the OAuth error `invalid_grant` as `ErrUnauthorized`; any other failure of the token endpoint is the call's
error. Renewals of one connector are made one at a time, by a lock per connector in the kept grant (D-13). `ServeHTTP`
accepts as `error` only the codes of RFC 6749 §4.1.2.1 and tells any other as `invalid_request`. Only
`invalid_grant` asks for a sign-in again. A sign-in ended by the removal of its connector tells the owner nothing
and drops nothing; a request that waits for its link is answered `<title> did not sign in: the connector is
removed`. The connector's lock is never forgotten (D-13): a waiter on an old lock and a newcomer would hold
different locks, and a name removed and connected again could get the old header (review 4, item 5). The map keeps
one small lock for every name used in the process.

### D-7. States by name (defect 9)

`Store.SetState(ctx, connector string, tools []string, state string)` writes by the tools' names in one statement;
`Store.SetTools` of a refresh runs in one transaction that reads the present states and writes the new list. A
changed tool that is `off` stays `off`; a changed tool that is `free` becomes `asks` (review 2, item 8). A tool that
is `off` is never removed by a refresh: when the server, or a bound, leaves it out, its row stays `off` after the
new tools until the connector is removed, and when the server lists it again its definition is updated and it stays
`off`. The text of a refresh holds the line `Left out:` as a connection's does (review 3, item 5). `compare` names
as gone only a tool the refresh removes, so a tool kept as `off` is never named gone (review 4, item 6).

### D-8. Placeholders (defect 13)

A required header whose declared value has more than one placeholder makes the connection end with
`<title> declares the header <name> with more than one value to fill; Duq does not connect it.`.

### D-9. The mark of a server that is not checked

`featured.json` is the one list of the servers the project checked; it grows with the versions. `Manager` knows of
a resolved server whether it came from that list: `resolve` says so of a server it took from the featured branch,
by its name or its address, and of no other, so a registry entry at a shipped address is not checked. `serverLine` appends ` (not checked by Duq)` to the line of a
server that did not; the card of `connectors_connect` (D-4) appends the line `Not checked by Duq.` for one. The
mark is a constant of `internal/connectors`, one for the line and one for the card. Nothing is stored: a kept
connector is checked when its name is a name of `featured.json` (D-4 keeps a registry server from taking one, and an
address whose host's name is a shipped name is kept as `<name>-address`). `Asks for:` names only the required
headers whose declared value asks for the owner's key (`asked`), not those with a fixed value.

### D-10. Tests

A unit test per scenario, with the in-memory stores and a `http.RoundTripper` of the test; the dialer's rule is
tested by calling its `Control` with addresses; the contract suite of the store gains the states by name.

### D-11. A kept schema is taken by every engine (review 2, item 1)

`tools.ObjectSchema` is the one rule of an input schema every engine takes, and it is exactly the rule of the bridge's
SDK, go-sdk v1.9.1, and nothing more (review 4, item 1): a JSON object whose `type` is `"object"` (`Server.AddTool`
panics otherwise, `mcp/server.go:347`, `:359`, `:362`), that holds the keyword `x-mcp-header` nowhere (`AddTool`
panics on it in every place but a primitive property, `mcp/streamable_headers.go`, and Duq gives the model no
header mapping of a server), and that nests no deeper than 1000 levels, the constant `maxDepth`: the SDK parses a
schema by its `internal/json`, whose `defaultMaxDepth` is 1000 (`internal/json/json.go:21`), while `encoding/json`
takes 10000, so a deeper schema would pass Go's decoder and panic in `SetStep`. A schema is not resolved as a JSON
Schema: the SDK does not resolve a raw schema, and a resolver refuses schemas every engine takes, as a `pattern` with
lookahead (zod's `z.email()`) or draft-04's `"exclusiveMinimum":true`. There is no `recover`. The goose Go migration
`0004_connector_tools_schema.go` deletes the kept rows of earlier versions that `tools.ObjectSchema` refuses (review 4,
item 2): SQL cannot apply the rule, it deleted a schema that only mentions `x-mcp-header` in a description and missed
an escaped key. `choose` leaves out, and names, a tool whose schema is not one; `mcpbridge.normalizeSchema` uses the same
rule, so a kept tool never fails a step of an engine that uses the bridge.

The store needs no bound of its own on depth (review 2, item 11; review 3, item 9): the real Postgres keeps a schema
nested 10000 levels deep, the most Go's `encoding/json` takes, as `test/integration` shows, whatever
`DUQ_CONNECTORS_TEXT_LIMIT` is; the bound of 1000 is the bridge's.

### D-12. The definitions of a server are bounded together (review 2, item 2)

`choose` adds up the bytes of the name, description and schema of every tool it keeps, in the server's order, and
leaves out, and names, a tool that would take the sum past `DUQ_CONNECTORS_DEFINITIONS_LIMIT`; a later, smaller tool
may still be kept.

### D-13. A removal is serialized with a renewal (review 2, item 3)

The lock of a connector's renewals is a channel of one slot (`mcp.OAuth.Renewing`), so that a test's bubble of
`testing/synctest` sees a waiter as blocked. A renewal holds it from the read of the kept grant to its keeping; a
sign-in holds it while it keeps its grant; `drop` holds it for the whole removal and keeps it. `Keep` reads the
connector first and refuses, with `ErrNotFound`, one that is removed, so no `oauth/<name>` is written after a
removal. `drop` deletes both secrets whatever the store's `Remove` answered, and a connector already removed is no
error, so two removals of one connector both end with `<title> is removed.`.

`Manager.Key` reads the connector and its kept keys, decides which header waits, and writes `connector/<name>`, all
under the same lock (review 4, item 5), so a removal leaves no key, a connector removed meanwhile answers
`Nothing asks for a key.`, and two keys sent at once keep both headers. An action whose connector is removed while
it runs — a refresh, a setting of tools, the keeping of a connection's tools — answers that action's text of an
unknown connector, `No MCP server is connected as <name>.`, not an error of the core (review 3, item 8).

The token source `keeping` has its own mutex around `Token()`, which reads and writes its grant; the lock of the
connector stays for the renewal (review 2, item 9).

### D-14. A server's text cannot forge a line (review 2, item 4)

`registry.Shown` is the one function of a text of a server or of the registry shown to the owner: its first line,
without the runes of the Unicode categories Cc, Cf, Zl and Zp (the line and paragraph separators, review 4, item
4), cut at `registry.ShownLength`, 200, characters. It is applied
where the text enters: `registry` keeps an entry's title, description and headers' descriptions shown, and offers no
entry whose name is not plain (`registry.Plain`) or one of whose headers' names is not a token of RFC 9110 (the one
check `token` of `registry.entry`; a header's name is never altered, review 3, item 7); `resolve` shows the host it titles an address by; `choose`
leaves out a tool whose name is not plain, since a name cannot be altered. A tool's description is kept whole for the
model, and every text of the owner that holds it — a card, the text of a connection — shows it by `Shown`; the names
of `Left out:` too.

### D-15. The owner's key stays at the server's origin (review 2, item 6)

The round tripper `headers` of `mcp.Client` knows the origin of the server's address — scheme, host in lower case
without a trailing dot, and port, the scheme's port when none is named — and refuses a request to another origin with `<scheme>://<host> is not the
server's address`, before it sets a header; the SSE transport's `endpoint` event cannot send the key elsewhere. The
SDK does not keep the error of a request it fails, so `headers` notes it and the session's error is that note, as
`bounded` does for the body. The requests of a sign-in go through the client of the authorization handler, over the
given transport and not through `headers`, so they carry no key of the server.

### D-16. A tool gone before its approved call (review 2, item 12)

`Provider.Call` of a server's tool that is off or gone by the time the approved call runs answers
`tools.Result{Content: "<name> is not a tool of Duq any more.", IsError: true}`, not an error of the core.

## Risks / Trade-offs

- A server on the owner's own network cannot be connected by address → the price of refusing private addresses;
  such a server is the subject of `local-connectors`.
- A `connectors_set_tools` approved by its card sets the named tools even if a refresh changed one of them between
  the card and the approval → the card names the tools, and every later change of a free tool makes it ask again.

## Migration Plan

`0003_events_json.sql` turns `events.data` into `json`, applied at start; no other table changes.
