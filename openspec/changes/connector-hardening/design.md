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

### D-2. One rule for every address (defects 2, 3, 14)

`connectors.Address(raw string) (*url.URL, error)` accepts `https`, a host, no user information, no query, no
fragment; `resolve` applies it to an address given by hand and to a registry entry's. The refusal is
`<server> is not an address Duq connects to: <reason>`.

`cmd/duq/outside.go` builds the HTTP transport of the connectors with a `net.Dialer` whose `Control` refuses a
remote address that is loopback, private, link-local, unspecified or multicast (`netip.Addr`'s own predicates), so
every connection the client or the SDK opens — the server, an `endpoint` event's address, the OAuth metadata, the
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
`http.MaxBytesReader`.

### D-4. The cards (defects 5, 6, 10)

`tools.Tool` gains `Card func(ctx context.Context, arguments json.RawMessage) (card string, frozen json.RawMessage,
err error)`, nil for the tools that have none. For a tool that has one, the approval gate calls it before it records
the pending approval: the pending approval's description is `card` and its arguments are `frozen`, the arguments the
approved call runs with. A `frozen` of nil is a refusal: the gate records nothing and answers the model with `card`
as the tool's error. An `err` is the core's error.

- `connectors_connect`: the card resolves the server, as `Manager.Connect` does, and refuses what `Connect` refuses
  before it calls the server. The card is `Connect <title> — <address> (<transport>)`, with the line
  `Asks for: <header names>` when it asks for a key. `frozen` is the given arguments with the resolved connector
  under `connector`; the approved call connects that connector and resolves nothing.
- `connectors_set_tools` without tools: `frozen` is the given arguments with the names of the connector's tools
  under `tools`; the card is the tool's description, and the arguments on it name the tools.
- A server's tool: the card is `<connector title> (<host>): <tool>`, then the first line of the server's description
  cut at 200 characters; `frozen` is the given arguments.

`name.go`: a registry entry whose last segment is the name of a shipped server, or of a kept connector at another
address, is kept as `<last segment>-<the segment before it>`, cut to the name's length.

### D-5. Time (defect 7)

`Manager.begin` waits for the link within `DUQ_CONNECTORS_TIMEOUT`; when it passes, the sign-in is ended and the
text is `<title> did not sign in: its sign-in did not start in time`. `registry.Client` makes every request with
that timeout.

### D-6. The sign-in (defects 8, 11, 12)

`Manager.Remove` ends the connector's sign-in under way before it deletes the secrets. `mcp.Client.session` treats
only the OAuth error `invalid_grant` as `ErrUnauthorized`; any other failure of the token endpoint is the call's
error. Renewals of one connector are made one at a time: the kept grant's source of tokens holds a mutex per connector, and under it reads the kept grant from the store of secrets again before it asks the token endpoint, so the second of two calls finds the token the first renewed and asks nothing. `ServeHTTP`
accepts as `error` only the codes of RFC 6749 §4.1.2.1 and tells any other as `invalid_request`.

### D-7. States by name (defect 9)

`Store.SetState(ctx, connector string, tools []string, state string)` writes by the tools' names in one statement;
`Store.SetTools` of a refresh runs in one transaction that reads the present states and writes the new list.

### D-8. Placeholders (defect 13)

A required header whose declared value has more than one placeholder makes the connection end with
`<title> declares the header <name> with more than one value to fill; Duq does not connect it.`.

### D-9. Tests

A unit test per scenario, with the in-memory stores and a `http.RoundTripper` of the test; the dialer's rule is
tested by calling its `Control` with addresses; the contract suite of the store gains the states by name.

## Risks / Trade-offs

- A server on the owner's own network cannot be connected by address → the price of refusing private addresses;
  such a server is the subject of `local-connectors`.

## Migration Plan

None: no table changes.
