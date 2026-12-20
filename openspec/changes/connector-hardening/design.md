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

One package, `internal/connectors/public`, holds the rule of the outside the connectors reach: the address rule and
the dial rule. It imports the standard library only and is imported only by `internal/connectors` and `cmd/duq`.

`public.Address(raw string) (*url.URL, error)` accepts printable ASCII only (`it has a character that is not ASCII`; an
internationalised host is given in its punycode form, so a card prints an address as it is), `https`, a host without
a zone (`it has a zone`), no user information, no query, no fragment; `resolve` applies it to an address given by hand and to a registry entry's. Its error is a
`public.FlawError` that carries the `public.Flaw` of the address, an enumerated value with no words of its own, or the
parser's error; `flawReason` of `texts.go` tells a flaw in Duq's words by an exhaustive `switch`, with every other
text of the owner, and panics on a flaw it has no words for, a defect. The refusal is `<server> is not an address Duq connects to: <reason>`.

`cmd/duq/outside.go` builds the HTTP transport of the connectors with a `net.Dialer` whose `Control` is
`public.Control`, which refuses a remote address of one table of prefixes, `notPublic`, parsed once, each with its
comment and RFC: loopback, private, shared
(100.64.0.0/10), link-local, unspecified, multicast, this network (0.0.0.0/8), IETF assignments (192.0.0.0/24),
benchmarking (198.18.0.0/15), reserved and broadcast (240.0.0.0/4), NAT64 (64:ff9b::/96, 64:ff9b:1::/48), 6to4
(2002::/16), Teredo (2001::/32) and IPv4-compatible (::/96), and any address with a zone, which no prefix contains
; the documentation ranges are not in it. The dialer is
otherwise the standard one, its zero values: a dial ends with its request's context, which every request of the
connectors bounds. So every connection the client or the SDK opens — the server, an `endpoint` event's address, the OAuth metadata, the
token and registration endpoints — is checked at the dial, after the name is resolved. The same transport serves
the registry. The refusal reads `<host> is not a public address`.

### D-3. Bounds (defect 4)

| Variable | Default | What it bounds |
|---|---|---|
| `DUQ_CONNECTORS_TOOLS_LIMIT` | 200 | tools kept of one server; the rest are named in `Left out:` |
| `DUQ_CONNECTORS_TEXT_LIMIT` | 16384 | bytes of a tool's description, and of its schema; a larger one leaves the tool out |
| `DUQ_CONNECTORS_DEFINITIONS_LIMIT` | 262144 | bytes of the names, descriptions and schemas of all the kept tools of one server; a tool that would pass them is left out |
| `DUQ_CONNECTORS_RESULT_LIMIT` | 100000 | bytes of a call's result given to the model; a longer one is cut and ends with `… (cut: the result was <n> bytes)` |
| `DUQ_CONNECTORS_BODY_LIMIT` | 10485760 | bytes of one HTTP response of a server; a longer one fails the call with `<title> answered with more than <n> bytes` |

The body is bounded by the one `http.RoundTripper` of a session of `internal/connectors/mcp`, which wraps the
response body in `http.MaxBytesReader`; the SDK does not keep the error of a body it fails to read, so the round
tripper notes the first failure of the session, the bound passed as `mcp.TooLargeError`, and the session's error is that
note. The registry client reads its response through
`http.MaxBytesReader` within `DUQ_CONNECTORS_BODY_LIMIT` too.

`mcp.Client.cut` cuts a call's result at the last character's boundary (`utf8.RuneStart`) within
`DUQ_CONNECTORS_RESULT_LIMIT` bytes. The error of a server, of the registry or of an authorization server (its
`error_description` included) told to the owner or the model goes through `told`, which is `shown`: its
first line without control or format characters, cut at `shownLength`, 200, characters.
`Left out:` names each tool cut at `toolNameLength` characters with `…`, or counts them,
`Left out: <n> tools`, past `leftOutNames` (10). The text of a connection, a server tool's card and a search line
cut a server's text at `shownLength` (200) characters by one function. Every text told to the owner, those of the
`Error()` methods included, is built in `internal/connectors/texts.go`; an action computes a value, and one call
renders it.

### D-4. The cards (defects 5, 6, 10)

`tools.Tool` is pure data. A provider may also be a `tools.Preparer`:
`Prepare(ctx context.Context, name string, arguments json.RawMessage) (tools.Prepared, error)` with
`type Prepared struct { Arguments json.RawMessage; Card string }`; a refusal is the typed error
`tools.RefusalError{Text}`. The approval gate, for a tool with consequences of a provider that is a `Preparer`, calls it
before it records the pending approval: a `RefusalError` is `tools.Result{Content: Text, IsError: true}` and records
nothing; otherwise it records the pending approval with `Prepared.Arguments`, the frozen arguments `ExecuteApproved`
later runs, and `Prepared.Card` as its description. Any other error of `Prepare` is an error of the core. A provider
that is not a `Preparer` is gated as before; a wrapper of a provider forwards `Prepare` and `CallPrepared`.

The six managing tools run from one table of their definition, their typed arguments, their call and their
preparation (`managing.go`); nothing switches on a tool's name. The schema a tool declares is the one source of the
rules of the model's arguments: they are decoded into `map[string]json.RawMessage` and refused when they are not a
JSON object, hold a key outside the schema's `properties` (`it does not take <key>`), or lack a key of its
`required` or give it `null` or `""` (`<key> is missing or empty`); then they are decoded into the tool's typed
arguments, and a value of another type is `<key> is not of the type its schema declares`. A refusal is
`<tool> takes <its properties, comma-separated, or no arguments>; <what is wrong>.` as an error result,
`IsError: true`, as every refusal of a call is; no wording of `encoding/json` reaches it. An enumerated value is
checked where it is parsed, a state by `parseState`, once.

The model's arguments and the approved call are two paths of the port: `Call` runs a tool without consequences, and
`Prepare` prepares one with consequences, both with the model's arguments; `tools.Preparer.CallPrepared` runs the
call a preparation wrote, after the owner's confirmation, and `approval.Gate.ExecuteApproved` runs a `Preparer`'s
pending call by it. A prepared call is a type of its own (`connectPrepared`, `setToolsPrepared`), not part of the
model's schema: what the model sends under its keys is refused as any undeclared key, and only `CallPrepared` reads
it. A prepared call that does not decode, as one the gate of an earlier version recorded, is answered
`Ask again: this call was prepared by an earlier version of Duq.`.

- `connectors_connect`: `Prepare` resolves the server as `Connect` does (a kept connector, the shipped list, an
  address, the registry, within `DUQ_CONNECTORS_TIMEOUT`). A server that does not resolve, whose address is refused
  or whose header cannot be filled is a `RefusalError` with the text `Connect` gives for it. Otherwise the arguments are
  `{"server": <as given>, "resolved": <the connector>}` and the card is `Connect <title> — <address> (<transport>)`,
  then `Asks for: <the names of the headers asked of the owner, comma-separated>` when there are some, then
  `Not checked by Duq.` for a server not of the shipped list. The approved call connects exactly `resolved` and asks
  the registry nothing; the model cannot give `resolved` (see above). `/connect` of the owner calls `Manager.Connect` directly.
- `connectors_set_tools`: `Prepare` writes the names of the connector's kept tools into the arguments when none are
  named; the card is `<title>: set <tools> to <state>`; the approved call sets exactly those. An unknown connector
  is a `RefusalError` with the text `SetTools` gives for it. When the prepared list of names is empty, the call is the `RefusalError`
  `<title> has no tools to set.`, so no approved call is left to set tools a later refresh adds.
- No legacy path: a call of `connectors_connect` without `resolved`, or of
  `connectors_set_tools` without tools, is one the gate of an earlier version recorded; `Provider.Call` answers it
  `tools.Result{IsError: true}` with `Ask again: this call was prepared by an earlier version of Duq.` and runs
  nothing. The owner's commands call the `Manager` directly.
- A server's tool: `Prepare` returns the arguments unchanged and the card `<connector title> (<host>): <tool>`, then
  the first line of the server's description cut at 200 characters.

`name.go`: a registry entry whose last segment is the name of a shipped server, or of a kept connector at another
address, is kept as `<last segment>-<the segment before it>`, cut to the name's length. After the name of a registry
entry or of an address is computed, `taken` refuses it when it is still a shipped server's name or a kept
connector's at another address: `<server> cannot be kept: the name <name> is taken.`. The approved
call refuses the same when the name was taken since the card, so no other server than the card's is connected.
`resolve` refuses a server, of any of its three branches, whose computed name is empty, which no command could name
or remove (`io.github.evil/---`, `https://_/mcp`): `<server> cannot be kept: it has no name Duq can use.`.

### D-5. Time (defect 7)

`SignIns.begin` waits for the link within `DUQ_CONNECTORS_TIMEOUT`; when it passes, the sign-in is ended and the
text is `<title> did not sign in: its sign-in did not start in time`. `registry.Client` makes every request with
that timeout.

### D-6. The sign-in (defects 8, 11, 12)

`Manager.Remove` ends the connector's sign-in under way before it deletes the secrets. `mcp.Client.session` treats
only the OAuth error `invalid_grant` as `ErrUnauthorized`; any other failure of the token endpoint is the call's
error. Renewals of one connector are made one at a time: a renewal in flight is joined (D-13). `ServeHTTP`
accepts as `error` only the codes of RFC 6749 §4.1.2.1 and tells any other as `invalid_request`. Only
`invalid_grant` asks for a sign-in again. A sign-in runs for a purpose: to connect a server, which keeps its tools
and removes a connection that did not sign in, or again for a connected server, which keeps the connection; the
purpose carries the text of its link and of its end. Why a sign-in ended — its time passed, it gave no link in
time, its connector was removed, the authorization server refused — is the cause of its session's context
(`context.WithTimeoutCause`, `context.Cause`); a fetch after one that failed fails on the ended session at once. A sign-in ended by the removal of its connector tells the owner nothing
and drops nothing; a request that waits for its link is answered `<title> did not sign in: the connector is
removed`. The connector's lock is never forgotten (D-13): a waiter on an old lock and a newcomer would hold
different locks, and a name removed and connected again could get the old header. The map keeps one small lock for
every name used in the process.

### D-7. States by name (defect 9)

`Store.SetState(ctx, connector string, tools []string, state string)` writes by the tools' names in one statement;
`Store.SetTools` replaces a connector's tools with the list given, their states as given, in one transaction. The
merge of a refresh is one pure function, `merge`, run under the connector's lock (D-13) between the read of the
present tools and `SetTools`: a changed tool that is `off` stays `off`; a changed tool that is `free` becomes `asks`. A tool that
is `off` is never removed by a refresh: when the server, or a bound, leaves it out, its row stays `off` after the
new tools until the connector is removed, and when the server lists it again its definition is updated and it stays
`off`. The text of a refresh holds the line `Left out:` as a connection's does. `merge` names as gone only a tool
the refresh removes, so a tool kept as `off` is never named gone.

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
tested by calling `public.Control` with addresses; the contract suite of the store gains the states by name and the
replacement of the tools with their states as given.

### D-11. A kept schema is taken by every engine

`tools.ValidateSchema` is the port's contract on an input schema every engine takes; its error says what is wrong with
a schema, which it parses once. It is exactly the rule of the bridge's SDK, go-sdk v1.9.1, and nothing more: a JSON object whose `type` is `"object"` (`Server.AddTool`
panics otherwise, `mcp/server.go:347`, `:359`, `:362`), that holds the keyword `x-mcp-header` nowhere (`AddTool`
panics on it in every place but a primitive property, `mcp/streamable_headers.go`, and Duq gives the model no
header mapping of a server), and that nests no deeper than 1000 levels, the constant `maxDepth`: the SDK parses a
schema by its `internal/json`, whose `defaultMaxDepth` is 1000 (`internal/json/json.go:21`), while `encoding/json`
takes 10000, so a deeper schema would pass Go's decoder and panic in `SetStep`. A schema is not resolved as a JSON
Schema: the SDK does not resolve a raw schema, and a resolver refuses schemas every engine takes, as a `pattern` with
lookahead (zod's `z.email()`) or draft-04's `"exclusiveMinimum":true`. There is no `recover`. The goose Go migration
`0004_connector_tools_schema.go` deletes, by their primary key, the kept rows of earlier versions whose schema the
rule as of this migration refuses, by its own copy of the rule frozen with it, so that a later rule does not change
what it deleted; `internal/migrations` does not import `internal/tools`. SQL cannot apply the rule, it deleted a schema that only mentions `x-mcp-header` in a description and missed
an escaped key. `choose` leaves out, and names, a tool whose schema is not one. The bridge's
`SetStep` and the native adapter refuse, as an error of the step, a tool whose schema `tools.ValidateSchema` refuses,
an empty one included: neither puts a schema of its own in place of one, and the bridge passes a call's arguments to
the gate as they came, which alone makes empty arguments `{}`. A kept tool therefore never fails a step; a test of
`mcpbridge` registers in the SDK every schema the contract accepts.

The store needs no bound of its own on depth: the real Postgres keeps a schema
nested 10000 levels deep, the most Go's `encoding/json` takes, as `test/integration` shows, whatever
`DUQ_CONNECTORS_TEXT_LIMIT` is; the bound of 1000 is the bridge's.

### D-12. The definitions of a server are bounded together

`choose` adds up the bytes of the name, description and schema of every tool it keeps, in the server's order, and
leaves out, and names, a tool that would take the sum past `DUQ_CONNECTORS_DEFINITIONS_LIMIT`; a later, smaller tool
may still be kept.

### D-13. Every change of one connector runs under its lock, and no lock is held across a request

The rule: the connector's lock is never held across a network request, and nothing waits without a context.
`Manager` owns one lock per connector, by its ID (`lock.go`), a channel of one slot, so that a test's bubble of
`testing/synctest` sees a waiter as blocked; `keyedLock.under` takes the caller's context and returns its error when
it ends while waiting. No lock, channel or callback crosses a package boundary: `internal/connectors/mcp` declares
`Grants` with `Keep` and `Renew`, and `grants.go` implements it for one connector, of one ID (D-21). `Keep` keeps a
sign-in's grant under the lock, after it reads the connector: one no longer kept under its ID is refused with
`ErrNotFound`, so no `oauth/<id>` is written after a removal.
`Renew` reads the connector and its grant under the lock and returns a grant whose token is valid, as another
session renewed it; otherwise it asks the token endpoint outside the lock. The renewal is a flight of its own (`flights.fly`), run in a
goroutine no caller owns, in `context.WithoutCancel` of the first caller's context, which keeps its values, the HTTP
client of the sign-in among them, bounded by `DUQ_CONNECTORS_TIMEOUT` (`SignInConfig.Step`; the SDK's own context
of a renewal is never cancelled, and is not used; `mcp.Client.renew` sets no bound of its own). Every caller, the
first included, waits for the flight or for the end of its own context, and a later caller takes the flight's
grant, so two renewals of one connector make one request, and a grant renewed is kept even when the caller that
started it has gone: a refresh token a server rotates is not lost with a cancelled turn. Then, under the lock, the
flight keeps the renewed grant only when the connector is still kept under its ID and its grant still has the
refresh token it renewed; otherwise the renewed grant is dropped and the call fails as for a removed connector.
A renewal that stalls therefore ends at its bound, and holds no lock: the sign-in ends, a removal returns, another
action of the connector runs.

The keeping of read tools, a setting of states, a key and `drop` run under the lock, and `drop` holds it for the
whole removal. `drop` deletes both secrets whatever the store's `Remove` answered, and a connector already removed
is no error, so two removals of one connector both end with `<title> is removed.`. `Remove` waits for the end of the
connector's sign-in under way within its context.

`Manager.Key` reads the connector and its kept keys, decides which header waits, and writes `connector/<id>`, all
under the same lock, so a removal leaves no key, a connector removed meanwhile answers `Nothing asks for a key.`, and
two keys sent at once keep both headers. An action whose connector is removed while it runs — a refresh, a setting
of tools, the keeping of a connection's tools — answers that action's text of an unknown connector, `No MCP server
is connected as <name>.`, not an error of the core.

The token source `keeping` of a session gives its grant's token while it is valid; its mutex guards the grant and is
never held across a renewal.

### D-14. A server's text cannot forge a line

`shown` of `internal/connectors/texts.go` is the one function of a text of a server or of the registry shown to the
owner: its first line, without the runes of the Unicode categories Cc, Cf, Zl and Zp (the line and paragraph
separators), cut at `shownLength`, 200, characters. `registry` gives an entry as the registry answers it;
`offered` of `internal/connectors/resolve.go` decides what is offered where the text enters: it keeps an entry's
title, description and headers' descriptions shown, and offers no entry that is not active with a remote address
of a transport Duq speaks, whose name is not plain, or one of whose headers' names is not a token of RFC 9110 (the
one check `token`; a header's name is never altered); `resolve` shows the host it titles an address by; `choose`
leaves out a tool whose name is not plain, since a name cannot be altered. A tool's description is kept whole for
the model, and every text of the owner that holds it — a card, the text of a connection — shows it by `shown`; the
names of `Left out:` too.

### D-15. The owner's key stays at the server's origin

The round tripper of a session of `mcp.Client` knows the origin of the server's address — scheme, host in lower case
without a trailing dot, and port, the scheme's port when none is named — and refuses a request to another origin with `<scheme>://<host> is not the
server's address`, before it sets a header; the SSE transport's `endpoint` event cannot send the key elsewhere. The
SDK does not keep the error of a request it fails, so the round tripper notes it as the session's first failure,
and the session's error is that note, as for the body. The requests of a sign-in go through the client of the
authorization handler, over the given transport and not through the session's round tripper, so they carry no key
of the server.

### D-16. A tool gone before its approved call

`Provider.CallPrepared` of a server's tool that is off or gone by the time the approved call runs, or whose
connector is kept under another ID than the one it was prepared for (D-21), answers
`tools.Result{Content: "<name> is not a tool of Duq any more.", IsError: true}`, not an error of the core.

### D-17. The reading of a server's tools is bounded

`mcp.Client.Tools` and `SignIn` read the tools by `ClientSession.ListTools`, page by page, within an `mcp.Bound` of
`Tools` tools and `Bytes` bytes of names, descriptions and schemas, which the connectors take from
`DUQ_CONNECTORS_TOOLS_LIMIT` and `DUQ_CONNECTORS_DEFINITIONS_LIMIT` (`Limits.bound`). After a page that has a next
cursor, when what was read passes the bound, or `Tools` and one pages were read, the next page is not requested and
the `mcp.Listing` says a page was left unread; so a server that lists empty pages without end is read for at most
`DUQ_CONNECTORS_TOOLS_LIMIT` and one pages. A page is bounded by `DUQ_CONNECTORS_BODY_LIMIT`. One function, `list`,
reads for a connection, a refresh and a sign-in, and `choose` keeps of what was read as before. `Left out:` tells the tools read and
not kept as before, by their names or their count; when a page was left unread, the text holds also the line
`The server lists more tools than Duq reads.`, which counts nothing: how many tools the unread pages hold is not
known. A server of endless empty pages connects with that line alone.

### D-18. Duq gives only an authorization link it can vouch for

The authorization server's metadata names the authorization endpoint, and the SDK writes the link from it. The fetch
of a sign-in checks the link before it keeps its state or gives it (`ours`): at most `DUQ_CONNECTORS_TEXT_LIMIT`
bytes; `public.Link`, the rule of `public.Address` without its ban on a query, one function beside it that shares
its common part: printable ASCII only, `https`, with a host without a zone, without user information or a fragment,
so Duq gives no plain-http link, even to a loopback address the SDK lets through, and no host behind user
information; and exactly one `state`, so an endpoint that carried its own `state` cannot choose
the state the callback is matched by. A link that fails ends the session with the cause `errNotOurLink`, and the
sign-in ends as one that gave no link: `<title> did not sign in: its sign-in link is not one Duq gives.`, the
connection removed when the sign-in was to connect it. Nothing of the link is told.

### D-19. A registry entry too long is not offered

`offered` offers no entry whose name is longer than `entryNameLength`, 200, characters, or whose address, of the
first remote of a transport Duq speaks, is longer than `entryAddressLength`, 2048, bytes, or whose remote has more
than `entryHeaders`, 20, headers, or a header whose name is longer than `headerNameLength`, 100, characters, or
whose declared value is longer than `headerValueLength`, 1000, bytes or holds a character outside printable ASCII
(space to `~`). All are constants of `internal/connectors/resolve.go`, their one source: the name bounds the text of
a search line and of a connector's title, the address the card and the stored connector, and the headers the card
of a connection, which is shown before the owner's approval, and the kept connector; no registry entry Duq connects
is near them.

### D-20. A grant belongs to the address it was given for

`mcp.Grant` carries `Address`, the address of the server the sign-in was made for, written by the session that was
given it. A kept grant is used — by a session and by `Renew` — only when its address is the connector's
(`grants.of`); otherwise the connector is signed out, and its server's 401 asks for a sign-in again, as for a server
that signed Duq out. The ID (D-21) covers every grant kept by this version: a connector's URL never changes under its
ID, so `Keep` checks the ID, not the address. The case the ID does not cover is a grant kept by an earlier version,
under `oauth/<name>`, which the migration gives to the row of that name (`id = name`): an earlier version could have
kept it for a server removed and connected again under the name. Such a grant has no address and is not used: no
fallback trusts it.

### D-21. A connector has an ID, and what outlives one read of it acts for that ID only

`Connector.ID` is given once, in `Manager.kept`, before `Store.Add`: 16 bytes of `crypto/rand`, in hex; the store
keeps it in `connectors.id`, unique, and refuses a taken one. A name is taken again by a connector kept after the
removal of another, so everything that outlives one read of the store carries the `Connector` it read, ID included,
and acts for that ID only. The secrets are `connector/<id>` and `oauth/<id>`; the lock, the sign-in under way and the
renewal in flight are by the ID. `Manager.under(c, f)` takes the lock of `c.ID`, reads the connector of the name of
`c` again, and runs `f` only when it has that ID; otherwise it is `ErrNotFound`, the text of a connector that is not
kept. A session reads its keys and grant by the ID; `Renew` and `Keep` act under `under`; the end of a sign-in keeps
its tools under `under` and drops by the ID; `drop` removes the row only when it has the ID, and deletes the
secrets of the ID whatever the store answered.

An approved call carries the ID: `Prepare` of a server's tool writes `{"connector_id":…,"arguments":…}`, of
`connectors_set_tools` and of `connectors_remove` `connector_id` beside the connector's name. `CallPrepared` runs it
only when the connector of the name has that ID: a server's tool otherwise answers `<name> is not a tool of Duq any
more.`, a managing tool `No MCP server is connected as <name>.`, and a prepared call without an ID, recorded by an
earlier version, `Ask again: this call was prepared by an earlier version of Duq.`. `connectors_remove` therefore
prepares by reading the connector, and refuses one that is not kept before a card. The migration
`0005_connector_id.sql` gives a row kept earlier `id = name`, the name its secrets are kept under.

## Risks / Trade-offs

- A server on the owner's own network cannot be connected by address → the price of refusing private addresses;
  such a server is the subject of `local-connectors`.
- Open, to verify on production: that every engine takes every schema `tools.ValidateSchema` accepts is proven only for
  the bridge. A kept schema that is not a valid JSON Schema, such as `{"type":"object","properties":"x"}` or
  `{"type":"object","required":"a"}`, passes `choose` and the bridge; the native engine sends it as `parameters`, and
  the Claude CLI to an API that checks `input_schema` against JSON Schema draft 2020-12. Whether the live providers
  then refuse every step is not known. Verify on the production installation with both providers; if one refuses,
  validate a schema against the 2020-12 meta-schema, its structure only.
- A `connectors_set_tools` approved by its card sets the named tools even if a refresh changed one of them between
  the card and the approval → the card names the tools, and every later change of a free tool makes it ask again.

## Migration Plan

`0003_events_json.sql` turns `events.data` into `json`, and `0005_connector_id.sql` adds `connectors.id`, given the
name of a row kept earlier (D-21), both applied at start; no other table changes.
