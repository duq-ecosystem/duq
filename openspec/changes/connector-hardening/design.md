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

`connectors.Address(raw string) (*url.URL, error)` accepts `https`, a host, no user information, no query, no
fragment; `resolve` applies it to an address given by hand and to a registry entry's. The refusal is
`<server> is not an address Duq connects to: <reason>`.

`cmd/duq/outside.go` builds the HTTP transport of the connectors with a `net.Dialer` whose `Control` refuses a
remote address that is loopback, private, shared (100.64.0.0/10), link-local, unspecified or multicast
(`netip.Addr`'s own predicates, and the prefix of RFC 6598), so every connection the client or the SDK opens — the server, an `endpoint` event's address, the OAuth metadata, the
token and registration endpoints — is checked at the dial, after the name is resolved. The same transport serves
the registry. The refusal reads `<host> is not a public address`.

### D-3. Bounds (defect 4)

| Variable | Default | What it bounds |
|---|---|---|
| `DUQ_CONNECTORS_TOOLS_LIMIT` | 200 | tools kept of one server; the rest are named in `Left out:` |
| `DUQ_CONNECTORS_TEXT_LIMIT` | 16384 | bytes of a tool's description, and of its schema; a larger one leaves the tool out |
| `DUQ_CONNECTORS_RESULT_LIMIT` | 100000 | bytes of a call's result given to the model; a longer one is cut and ends with `… (cut: the result was <n> bytes)` |
| `DUQ_CONNECTORS_BODY_LIMIT` | 10485760 | bytes of one HTTP response of a server; a longer one fails the call with `<title> answered with more than <n> bytes` |

The body is bounded by a `http.RoundTripper` of `internal/connectors/mcp` that wraps the response body in
`http.MaxBytesReader`; the SDK does not keep the error of a body it fails to read, so the round tripper notes the
bound passed and the session's error is `mcp.TooLarge`. The registry client reads its response through
`http.MaxBytesReader` within `DUQ_CONNECTORS_BODY_LIMIT` too.

`mcp.Client.Cut` cuts a call's result at the last character's boundary (`utf8.RuneStart`) within
`DUQ_CONNECTORS_RESULT_LIMIT` bytes; the error of a server or of the registry told to the owner or the model goes
through the same `Cut`. `Left out:` names each tool cut at `toolNameLength` characters with `…`, or counts them,
`Left out: <n> tools`, past `leftOutNames` (10). The text of a connection, a server tool's card and a search line
cut a server's text at `cardLength` (200) characters by one function.

### D-4. The cards (defects 5, 6, 10)

`tools.Tool` gains `Card func(arguments json.RawMessage) string`, nil for the tools that have none; the approval
gate shows its text in place of the description when it is set.

- `connectors_connect`: `Provider` resolves the server before the card; the card is
  `Connect <title> — <address> (<transport>)`, with `Asks for: <header names>` when it asks for a key, and the
  approved call connects exactly the resolved connector, carried in the pending approval's arguments.
- `connectors_set_tools` without tools: `Provider` writes the tools' names into the arguments before the card.
- A server's tool: `<connector title> (<host>): <tool>`, then the first line of the server's description cut at
  200 characters.

`name.go`: a registry entry whose last segment is the name of a shipped server, or of a kept connector at another
address, is kept as `<last segment>-<the segment before it>`, cut to the name's length.

### D-5. Time (defect 7)

`Manager.begin` waits for the link within `DUQ_CONNECTORS_TIMEOUT`; when it passes, the sign-in is ended and the
text is `<title> did not sign in: its sign-in did not start in time`. `registry.Client` makes every request with
that timeout.

### D-6. The sign-in (defects 8, 11, 12)

`Manager.Remove` ends the connector's sign-in under way before it deletes the secrets. `mcp.Client.session` treats
only the OAuth error `invalid_grant` as `ErrUnauthorized`; any other failure of the token endpoint is the call's
error. Renewals of one connector are made one at a time, by a mutex per connector in the kept grant. `ServeHTTP`
accepts as `error` only the codes of RFC 6749 §4.1.2.1 and tells any other as `invalid_request`.

### D-7. States by name (defect 9)

`Store.SetState(ctx, connector string, tools []string, state string)` writes by the tools' names in one statement;
`Store.SetTools` of a refresh runs in one transaction that reads the present states and writes the new list.

### D-8. Placeholders (defect 13)

A required header whose declared value has more than one placeholder makes the connection end with
`<title> declares the header <name> with more than one value to fill; Duq does not connect it.`.

### D-9. The mark of a server that is not checked

`featured.json` is the one list of the servers the project checked; it grows with the versions. `Manager` knows of
a resolved server whether it came from that list. `serverLine` appends ` (not checked by Duq)` to the line of a
server that did not; the card of `connectors_connect` (D-4) appends the line `Not checked by Duq.` for one. The
mark is a constant of `internal/connectors`, one for the line and one for the card. Nothing is stored: a kept
connector is checked when its name is a name of `featured.json` (D-4 keeps a registry server from taking one).

### D-10. Tests

A unit test per scenario, with the in-memory stores and a `http.RoundTripper` of the test; the dialer's rule is
tested by calling its `Control` with addresses; the contract suite of the store gains the states by name.

## Risks / Trade-offs

- A server on the owner's own network cannot be connected by address → the price of refusing private addresses;
  such a server is the subject of `local-connectors`.

## Migration Plan

None: no table changes.
