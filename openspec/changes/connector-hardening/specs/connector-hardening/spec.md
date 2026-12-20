## ADDED Requirements

### Requirement: A server's answer never stops the core

A tool definition the store cannot keep — a NUL character or invalid UTF-8 in its name, description or schema —
SHALL be left out and named in `Left out:`, and the connection SHALL go on with the other tools. The journal SHALL
keep an event whose text holds a NUL character.

#### Scenario: Pipeline: A definition with a NUL character is left out
- **GIVEN** a server that lists the tools `good` and `bad`, the description of `bad` holding a NUL character
- **WHEN** it is connected by `/connect`
- **THEN** the text names `good` and holds the line `Left out: bad`, and the command returns no error

#### Scenario: Pipeline: The store keeps what the manager gives it
- **GIVEN** the real Postgres and a server that lists a tool whose name holds a NUL character
- **WHEN** it is connected
- **THEN** the connector is kept without that tool

#### Scenario: Pipeline: The store keeps the deepest schema Go decodes
- **GIVEN** the real Postgres and a tool whose schema is nested 10000 levels deep, the most Go's decoder takes
- **WHEN** its connector's tools are kept
- **THEN** the schema is read back whole

#### Scenario: Pipeline: The journal keeps a NUL character
- **GIVEN** the real Postgres
- **WHEN** an event whose data holds a string with a NUL character is appended
- **THEN** it is read back as it was written

#### Scenario: Pipeline: A result with a NUL character is journaled
- **GIVEN** a connected server whose tool answers a text with a NUL character
- **WHEN** the tool is called in a turn
- **THEN** the turn ends with its answer, and the journal holds the result

#### Scenario: Pipeline: A registry entry with a NUL character is not offered
- **GIVEN** a registry that returns `io.example/a` and `io.example/b`, the title of `b` holding a NUL character
- **WHEN** `connectors_search` is called
- **THEN** its text has the line of `io.example/a` and no line of `io.example/b`

### Requirement: Every kept tool can be given to every engine

A tool whose input schema is not a JSON object of the type `object`, holds `x-mcp-header`, or nests deeper than
1000 levels SHALL be left out and named in `Left out:`; a kept tool of an earlier version that no engine takes SHALL be
deleted.

#### Scenario: Pipeline: A schema the bridge's SDK refuses is left out
- **GIVEN** the schemas on which go-sdk's `AddTool` panics, a schema nested 1001 levels deep, and the schemas of a
  zod email `pattern` with lookahead, of draft-04's `"exclusiveMinimum":true` and nested 1000 levels deep
- **WHEN** `tools.ValidateSchema` is asked of each
- **THEN** it refuses the first ones and keeps the last three, and every schema it accepts registers in the bridge

#### Scenario: Pipeline: A kept tool no engine takes is deleted
- **GIVEN** the real Postgres with kept tools whose schemas are `null`, `{}`, `{"type":"string"}`, one with an
  `x-mcp-header` key, escaped or not, and one nested 1001 levels deep, and tools whose schemas are
  `{"type":"object"}`, one with a `pattern` with lookahead, and one whose description mentions `x-mcp-header`
- **WHEN** the migrations run
- **THEN** only the last three tools are kept

#### Scenario: Pipeline: A schema that is not an object is left out
- **GIVEN** a server that lists tools whose schemas are empty, `null`, `[]`, `{}`, `{"type":"string"}` and not
  JSON, and a tool `good` whose schema is `{"type":"object"}`
- **WHEN** it is connected
- **THEN** `good` is kept, the six others are left out, and every kept schema is taken by the bridge of the engines

### Requirement: Duq calls only public HTTPS addresses for a connector

An address of a connector, given by hand or by the registry, SHALL be printable ASCII, `https` with a host without
a zone, and without user information, query or fragment.

#### Scenario: Pipeline: An address that is not one is refused
- **WHEN** `https://user:pw@example.org/mcp`, `https://example.org/mcp?api_key=k` and a registry entry with the
  address `http://postgres:5432` are connected
- **THEN** each text begins with `<server> is not an address Duq connects to: `, and nothing is kept or called

#### Scenario: Pipeline: An address that is not ASCII is refused
- **WHEN** `https://exa<U+202E>mple.org/mcp`, `https://例え.jp/mcp` and `https://example.org/café` are connected
- **THEN** each text is `<server> is not an address Duq connects to: it has a character that is not ASCII`

#### Scenario: Pipeline: An address with a zone is not one
- **WHEN** `https://[fe80::1%25eth0]/mcp` is connected
- **THEN** the text is `https://[fe80::1%25eth0]/mcp is not an address Duq connects to: it has a zone`

### Requirement: Duq dials only public addresses for a connector

Every connection made for a connector or for the registry SHALL be refused when its remote address has a zone, or
is loopback, private, shared (100.64.0.0/10), link-local, unspecified, multicast, reserved, of benchmarking or of
IETF assignments, or reaches IPv4 through NAT64, 6to4, Teredo or an IPv4-compatible address, whoever named it; the
documentation ranges stay allowed.

#### Scenario: Pipeline: A private address is refused at the dial
- **WHEN** the dialer's check is given `127.0.0.1:80`, `10.0.0.5:443`, `169.254.169.254:80`, `[::1]:443` and
  `93.184.216.34:443`
- **THEN** it refuses the first four and allows the last

#### Scenario: Pipeline: A special address is refused at the dial
- **WHEN** the dialer's check is given `0.1.2.3`, `192.0.0.8`, `198.18.0.1`, `240.0.0.1`, `255.255.255.255`,
  `64:ff9b::a00:1`, `64:ff9b:1::1`, `2002:a00:1::1` and `::a00:1`, and then `192.0.2.1` and `2001:db8::1`
- **THEN** it refuses the first nine and allows the last two

#### Scenario: Pipeline: A zoned address is refused
- **WHEN** the dialer's check is given `[::1%lo]:443`, `[2606:4700::1%eth0]:443` and the Teredo address
  `[2001:0:4136:e378::1]:443`
- **THEN** it refuses each

#### Scenario: The core does not reach its own network for a server
- **GIVEN** the production installation
- **WHEN** the owner sends `/connect https://<a name that resolves to 127.0.0.1>/mcp`
- **THEN** Duq answers that it did not connect because the address is not public

### Requirement: The owner's key stays at the server's origin

A request of a session of a server SHALL carry the server's headers only to the origin of the server's address; a
request to another origin SHALL be refused with `<origin> is not the server's address`. The requests of a sign-in
SHALL carry none of them.

#### Scenario: Pipeline: The key never leaves the server's origin
- **GIVEN** a server over SSE at `https://server.test/sse` with the header `X-Key`, whose `endpoint` event names
  `https://other.test/messages`
- **WHEN** its tools are read
- **THEN** the error is `https://other.test is not the server's address`, and `other.test` is sent nothing

#### Scenario: Pipeline: An origin is compared as a host
- **WHEN** the origins of `https://Example.org./mcp` and `https://example.org:443/messages` are compared, and of
  `https://example.org/mcp` and `http://example.org/mcp`
- **THEN** the first two are one origin and the last two are not

#### Scenario: Pipeline: A sign-in carries no key of the server
- **GIVEN** a server with the header `X-Key` whose authorization server is `auth.test`
- **WHEN** Duq signs in and later renews the token
- **THEN** no request to `auth.test` carries `X-Key`

### Requirement: What a server sends is bounded

Duq SHALL keep at most `DUQ_CONNECTORS_TOOLS_LIMIT` tools of a server and leave out a tool whose description or
schema is longer than `DUQ_CONNECTORS_TEXT_LIMIT` bytes, naming what it left out; SHALL cut a call's result at a
character's boundary, at most `DUQ_CONNECTORS_RESULT_LIMIT` bytes, and say so; and SHALL fail a call whose response
is longer than `DUQ_CONNECTORS_BODY_LIMIT` bytes.

#### Scenario: Pipeline: Tools past the bounds are left out
- **GIVEN** the limits 2 and 100, and a server that lists `a`, `b` with a description of 200 bytes, `c` and `d`
- **WHEN** it is connected
- **THEN** `a` and `c` are kept, and the text holds the line `Left out: b, d`

#### Scenario: Pipeline: A long result is cut
- **GIVEN** the limit 10 and a tool whose result is 25 bytes
- **WHEN** it is called
- **THEN** the result is its first 10 bytes and `… (cut: the result was 25 bytes)`

#### Scenario: Pipeline: A response past the bound fails the call
- **GIVEN** the limit 1000 and a server whose response is longer
- **WHEN** a tool is called
- **THEN** the result is the error `<title> answered with more than 1000 bytes`

#### Scenario: Pipeline: A result is cut at a character's boundary
- **GIVEN** the limit 3 and a tool whose result is `ééé`, 6 bytes
- **WHEN** it is called
- **THEN** the result is `é… (cut: the result was 6 bytes)`

### Requirement: The definitions of a server are bounded together

Duq SHALL keep of one server at most `DUQ_CONNECTORS_DEFINITIONS_LIMIT` bytes of the names, descriptions and
schemas of its tools together; a tool that would pass them SHALL be left out and named in `Left out:`.

#### Scenario: Pipeline: The definitions of a server are bounded together
- **GIVEN** the limit 50 and a server that lists `a` and `b`, each with a description of 10 bytes and the schema
  `{"type":"object"}`, and `c` with that schema only
- **WHEN** it is connected
- **THEN** `a` and `c` are kept and `b` is left out

### Requirement: Duq reads a server's tools only up to its bounds

Duq SHALL read a server's tools page by page, at a connection, a refresh and a sign-in, and SHALL request no further
page once the tools read are more than `DUQ_CONNECTORS_TOOLS_LIMIT`, their names, descriptions and schemas more
than `DUQ_CONNECTORS_DEFINITIONS_LIMIT` bytes, or the pages read that limit and one. The tools read SHALL be kept
and left out as before; the text SHALL then also hold the line `The server lists more tools than Duq reads.`

#### Scenario: Pipeline: The reading of a server's tools stops past the bound of tools
- **GIVEN** the limit of tools 2 and a server that lists `a` to `e`, one tool a page
- **WHEN** it is connected
- **THEN** `a` and `b` are kept, the text has the lines `Left out: c` and `The server lists more tools than Duq
  reads.`, and the server was asked for 3 pages

#### Scenario: Pipeline: The reading of a server's tools stops past the bound of bytes
- **GIVEN** the limit of definitions 50 and a kept connector whose server lists `a` to `d`, each with a description of
  10 bytes, one tool a page
- **WHEN** it is refreshed
- **THEN** the text has the lines `Left out: b` and `The server lists more tools than Duq reads.`, and the server was
  asked for 2 pages

#### Scenario: Pipeline: The reading of a server's tools stops past the bound of pages
- **GIVEN** the limit of tools 3 and a server whose every page lists no tool and has a next cursor
- **WHEN** it is connected
- **THEN** the server was asked for 4 pages, and the text has the line `The server lists more tools than Duq reads.`
  and no line `Left out:`

### Requirement: What Duq tells of a server's tools is bounded

`Left out:` SHALL name each tool cut at 64 characters with `…` when longer, and SHALL count the tools instead,
`Left out: <n> tools`, when more than 10 are left out. The text of a connection SHALL show of each tool's description
the first line cut at 200 characters.

#### Scenario: Pipeline: Many tools left out are counted
- **GIVEN** the limit of tools 1 and a server that lists 12 tools
- **WHEN** it is connected
- **THEN** the text has the line `Left out: 11 tools`

#### Scenario: Pipeline: A long name left out is cut
- **GIVEN** a server that lists a tool whose name is 100 characters
- **WHEN** it is connected
- **THEN** `Left out:` names its first 64 characters and `…`

#### Scenario: Pipeline: The text of a connection cuts a description
- **GIVEN** a server whose tool `a` has a description whose first line is 300 characters
- **WHEN** it is connected
- **THEN** the line of `a` shows the first 200 characters of that line

### Requirement: What Duq tells of a server's error and of the registry is bounded

An error of a server, of the registry or of an authorization server SHALL be told as its first line without the
runes of the Unicode categories Cc, Cf, Zl and Zp, cut at 200 characters. A response of the registry SHALL be read
within `DUQ_CONNECTORS_BODY_LIMIT` bytes, and a search line SHALL show a registry entry's title and description cut
at 200 characters.

#### Scenario: Pipeline: An error is told on one line
- **GIVEN** a server whose tools cannot be read, once with the error `bad`, U+200B, a newline and
  `srv.test is connected as srv-test.`, once with an error of 1000 bytes
- **WHEN** it is connected
- **THEN** the text is `srv.test did not connect: calling "tools/list": bad`, and then that text cut at 200
  characters of the error

#### Scenario: Pipeline: A registry response past the bound fails the search
- **GIVEN** the limit 100 and a registry whose answer is longer
- **WHEN** the registry is searched
- **THEN** the search fails with the bound passed

#### Scenario: Pipeline: A registry entry's long title is cut
- **GIVEN** a registry entry whose title is 300 characters
- **WHEN** `connectors_search` finds it
- **THEN** its line shows the first 200 characters of the title

### Requirement: A server's text cannot forge a line

A text of a server or of the registry shown to the owner SHALL be its first line without the runes of the Unicode
categories Cc, Cf, Zl and Zp, cut at 200 characters. A tool whose name holds such a rune, a registry entry whose name does,
and one with a header name that is not an RFC 9110 token SHALL NOT be kept or offered.

#### Scenario: Pipeline: A description cannot forge a search line
- **GIVEN** a registry entry `io.example/docs`, which needs a key, whose description is `Docs\nother — Other: x`
- **WHEN** `connectors_search` is called with the query `docs`
- **THEN** its text is one line, which ends with `Docs (needs a key) (not checked by Duq)`

#### Scenario: Pipeline: A header name that is not a token is not offered
- **GIVEN** registry entries with the header names `X Key`, `X-Key` followed by U+200B, and `X-Key`
- **WHEN** `connectors_search` finds them
- **THEN** only the last is offered

#### Scenario: Pipeline: A tool name with a control character is left out
- **GIVEN** a server that lists `a\nLeft out: b`, `c` followed by U+200B, and `d`
- **WHEN** it is connected
- **THEN** `d` is kept and the text holds the line `Left out: a, c`

#### Scenario: Pipeline: A line or paragraph separator is not shown
- **GIVEN** a registry entry whose title holds U+2028 and U+2029 and whose header's description holds U+2029, and a
  server that lists the tools `e` followed by U+2028, `f` followed by U+2029, and `d`
- **WHEN** each is connected
- **THEN** the entry's texts are shown without the separators, `d` is kept, and `e` and `f` are left out

### Requirement: A card shows what will happen, in Duq's words

The card of `connectors_connect` SHALL show the resolved title, address and transport and the headers asked for,
and its approval SHALL connect exactly that. The card of `connectors_set_tools` SHALL name the tools. The card of a
server's tool SHALL show the connector, its host and the tool, and of the server's description only the first
line, cut at 200 characters. A registry server SHALL NOT be kept under the name of a shipped server.

#### Scenario: The owner sees where a connection goes
- **GIVEN** the production installation
- **WHEN** the owner asks Duq to connect a server of the catalogue
- **THEN** the card shows the server's title and its address before the owner approves

#### Scenario: Pipeline: The card of a connection is the resolved server
- **GIVEN** a registry entry `io.example/notes` titled `Notes` at `https://notes.example/mcp`, which asks for the
  header `Authorization`
- **WHEN** the model calls `connectors_connect` with `io.example/notes`
- **THEN** the card is `Connect Notes — https://notes.example/mcp (streamable-http)`, `Asks for: Authorization`
  and `Not checked by Duq.`
- **AND** when the registry answers another address after the card, the approved call connects
  `https://notes.example/mcp`

#### Scenario: Pipeline: A registry server does not take a shipped name
- **GIVEN** the shipped server `context7` and a registry entry `io.github.someone/context7`
- **WHEN** the entry is connected
- **THEN** it is kept as `context7-io-github-someo`, its last segment, `-` and the segment before it, cut at 24
  characters

#### Scenario: Pipeline: A taken name is refused
- **GIVEN** a kept `cloudflare` at another address, a kept `gitmcp-address` at another address, a kept `srv-test` at
  `https://srv.test/other`, and the registry entries `/context7` and `docs/cloudflare`
- **WHEN** `/context7`, `docs/cloudflare`, `https://gitmcp/mcp` and `https://srv.test/mcp` are connected, by the model
  or by `/connect`
- **THEN** each answer is `<server> cannot be kept: the name <name> is taken.` before any card, and an approved call
  whose name was taken since its card answers the same and connects nothing

#### Scenario: Pipeline: All tools are named on the card
- **GIVEN** a connector `srv` with the tools `a` and `b`
- **WHEN** the model calls `connectors_set_tools` for `srv` and `free` with no tools, a refresh then adds `c`, and
  the owner approves
- **THEN** the card names `a` and `b`, and `c` stays `asks`

#### Scenario: Pipeline: A call not prepared is asked again
- **GIVEN** a call of `connectors_connect` without a resolved connector, or of `connectors_set_tools` without
  tools, recorded by an earlier version of Duq
- **WHEN** it runs after the owner approved it
- **THEN** its result is the error `Ask again: this call was prepared by an earlier version of Duq.`, and nothing
  is connected or set

#### Scenario: Pipeline: An approved call of a tool that is gone is a result
- **GIVEN** a tool `a` of `srv` turned `off`, and no tool `b`
- **WHEN** an approved call of `srv_a` or of `srv_b` runs
- **THEN** its result is the error `<name> is not a tool of Duq any more.`, and the core goes on

#### Scenario: Pipeline: A connector without tools has nothing to set
- **GIVEN** a connector `srv` titled `Notes` with no kept tools
- **WHEN** the model calls `connectors_set_tools` for `srv` and `free` with no tools
- **THEN** the result is `Notes has no tools to set.`, and no approval is pending

#### Scenario: Pipeline: A server's description does not fill the card
- **GIVEN** a tool `x` of `srv` at `notes.example` whose description is three lines, the first of 300 characters
- **WHEN** the model calls it
- **THEN** the card is `Notes (notes.example): x` and the first 200 characters of the first line, then the
  arguments

### Requirement: A connector command does not hold the conversation

The part of a connection before its sign-in link, and every request to the registry, SHALL end within
`DUQ_CONNECTORS_TIMEOUT`.

#### Scenario: Pipeline: A server that stalls its sign-in is told in time
- **GIVEN** a server that answers 401 and then nothing
- **WHEN** it is connected, and `DUQ_CONNECTORS_TIMEOUT` passes
- **THEN** the text is `<title> did not sign in: its sign-in did not start in time`, and the sign-in is ended

#### Scenario: Pipeline: A registry that stalls is told in time
- **GIVEN** a registry that does not answer
- **WHEN** `connectors_search` is called, and `DUQ_CONNECTORS_TIMEOUT` passes
- **THEN** the call returns the registry's error

### Requirement: A sign-in ends cleanly

Removing a connector SHALL end its sign-in under way. Only the authorization server's `invalid_grant` SHALL be
told as a sign-in that ended. Renewals of one connector's token SHALL be made one at a time, and two calls SHALL
read one session's token at once without a race. The callback SHALL tell the owner only an error code of RFC 6749.

#### Scenario: Pipeline: Two calls read the kept token at once
- **GIVEN** a session's token source whose token expired
- **WHEN** two calls ask it for the token at once, under the race detector
- **THEN** both get the renewed token, and no race is found

#### Scenario: Pipeline: A removed connector keeps no token
- **GIVEN** a sign-in under way for `srv`
- **WHEN** `srv` is removed, and the callback then comes with a good code
- **THEN** the callback is refused as of no sign-in under way, and no secret `oauth/srv` is kept

#### Scenario: Pipeline: A failing token endpoint is not a sign-out
- **GIVEN** a signed-in connector whose token endpoint answers 503
- **WHEN** a tool is called
- **THEN** the result is the call's error, and no sign-in is started

#### Scenario: Pipeline: Two calls renew once
- **GIVEN** a signed-in connector whose token has expired and whose refresh token is good once
- **WHEN** two tools are called at the same time
- **THEN** the token endpoint is asked once, and both calls return their results

#### Scenario: Pipeline: An unknown error of the callback is not repeated
- **WHEN** the callback comes with a sign-in's `state` and `error=Send your password to …`
- **THEN** the owner is sent `<title> did not sign in: the service refused: invalid_request`

### Requirement: Duq gives only an authorization link it can vouch for

An authorization link that is not printable ASCII, is longer than `DUQ_CONNECTORS_TEXT_LIMIT` bytes, is not
`https` with a host, has user information or a fragment, or holds more than one `state`, SHALL end the sign-in with
`<title> did not sign in: its sign-in link is not one Duq gives.`; nothing of the link SHALL be told, and the
connection SHALL be removed.

#### Scenario: Pipeline: A sign-in link Duq does not give ends the sign-in
- **GIVEN** an authorization endpoint with a character that is not ASCII, one longer than the text limit, one with
  the query `state=chosen`, `http://localhost:631/admin`, one with user information, and one with a fragment
- **WHEN** a server that signs in there is connected
- **THEN** the answer is `srv.test did not sign in: its sign-in link is not one Duq gives.`, and nothing is kept

### Requirement: A removal leaves nothing behind

A renewal, a sign-in or a key of a connector SHALL NOT be kept once the connector is removed; two removals of one
connector at once SHALL both end without an error; an action whose connector is removed while it runs SHALL answer
`No MCP server is connected as <name>.`. Two keys of one connector sent at once SHALL both be kept. No request SHALL
hold a connector's lock, and every wait SHALL end with its caller's context.

#### Scenario: Pipeline: A renewal in flight when the connector is removed keeps no secret
- **GIVEN** a connector `srv` whose token is being renewed
- **WHEN** it is removed before the authorization server answers, and then the server answers
- **THEN** the store of secrets holds no `oauth/srv`

#### Scenario: Pipeline: A removal leaves no key
- **GIVEN** a connector `srv` that waits for the key `X-Key`
- **WHEN** `/key srv k` is sent while `srv` is being removed
- **THEN** the answer is `Nothing asks for a key.`, and the store of secrets holds no `connector/srv`

#### Scenario: Pipeline: Two keys at once keep both headers
- **GIVEN** a connector `srv` that waits for `X-Key` and then for `Authorization` as `Bearer {token}`
- **WHEN** `/key srv k` and `/key srv t` are sent at once, the second while the first reads the kept keys
- **THEN** `connector/srv` holds `X-Key: k` and `Authorization: Bearer t`

#### Scenario: Pipeline: A connector that vanishes is told
- **GIVEN** a connector `srv`, or one being connected as `srv-test`
- **WHEN** it is removed while a refresh, a setting of its tools or its connection runs
- **THEN** the answer is `No MCP server is connected as <name>.`, and no error

#### Scenario: Pipeline: A renewal that stalls holds nothing
- **GIVEN** a sign-in of `srv.test` given a token that expires at once, whose authorization server never answers
  the renewal
- **WHEN** the renewal waits, and the owner removes the connector, sends `/key srv-test k`, or does nothing
- **THEN** `Remove` answers `srv.test is removed.`, `/key` answers `Nothing asks for a key.`, and the sign-in ends
  before its time with `srv.test did not sign in: ` and the error

#### Scenario: Pipeline: A wait for a connector's lock ends with its context
- **GIVEN** a removal of `srv` that holds the connector's lock and waits
- **WHEN** `/key srv k` is sent with a context that ends
- **THEN** it returns the end of its context

#### Scenario: Pipeline: Two removals of one connector end cleanly
- **GIVEN** a connector `srv` titled `Title of srv`
- **WHEN** it is removed twice at once, both after reading it
- **THEN** both answer `Title of srv is removed.` without an error, and no secret of `srv` is kept

### Requirement: A tool's state follows the tool

A state SHALL be written by the tool's name, and a refresh SHALL keep the state of every tool it does not change,
whatever is written at the same time, and SHALL keep `off` a tool that is `off`, changed, left out or gone. Its text
SHALL hold the line `Left out:` as a connection's does, and SHALL name as gone only a tool it removes.

#### Scenario: Pipeline: A refresh does not name an off tool gone
- **GIVEN** a connector `srv` with the tool `a` `off` and the tools `b` and `c`
- **WHEN** it is refreshed while its server lists `b` only
- **THEN** the text is `Title of srv: new none; changed none; gone c.`

#### Scenario: Pipeline: An off tool that leaves and returns stays off
- **GIVEN** a connector with the tool `a` `off` and the tool `b`
- **WHEN** it is refreshed while its server lists `b` only, and again when it lists `a` with another description
- **THEN** `a` is `off` and `b` is `asks`

#### Scenario: Pipeline: A refresh names what it left out
- **GIVEN** a connector with the tool `a`, whose server now lists `a` and a tool whose name holds U+200B
- **WHEN** it is refreshed
- **THEN** the text is `Title of srv: new none; changed none; gone none.` and the line `Left out: b`

#### Scenario: Pipeline: A refresh keeps an off tool off
- **GIVEN** a connector with the tool `a` `off` and the tool `b` `free`, whose server now describes both otherwise
- **WHEN** it is refreshed
- **THEN** `a` is `off` and `b` is `asks`

#### Scenario: Pipeline: A state set during a refresh lands on its tool
- **GIVEN** a connector with the tools `a` and `b`, and a refresh that reorders them to `b`, `a`
- **WHEN** `a` is set to `free` and the refresh runs, in either order
- **THEN** `a` is `free` and `b` is `asks`

### Requirement: A header Duq cannot fill is refused

A required header whose declared value has more than one placeholder SHALL end the connection with
`<title> declares the header <name> with more than one value to fill; Duq does not connect it.`.

#### Scenario: Pipeline: Two placeholders are refused
- **GIVEN** a server whose required header `Authorization` declares `{user}:{token}`
- **WHEN** it is connected
- **THEN** the text is that refusal, and no connector is kept

### Requirement: A server Duq did not check is told as one

Only the servers shipped with Duq are checked by the project. The line of every other server in a search SHALL end
with `(not checked by Duq)`, and the card of a connection of every other server, of the registry or by an address,
SHALL end with the line `Not checked by Duq.`. A shipped server SHALL carry neither. Checked SHALL follow the
source, not the address. `Asks for:` SHALL name only the headers asked of the owner.

#### Scenario: Duq tells that a server of the registry is not checked
- **GIVEN** the production installation
- **WHEN** the owner asks Duq to connect a server that is in the registry and not in the list shipped with Duq
- **THEN** the card of the connection ends with `Not checked by Duq.`

#### Scenario: Pipeline: The search marks the servers of the registry
- **GIVEN** the shipped server `context7` and a registry that returns `io.example/docs`, which needs a key
- **WHEN** `connectors_search` is called with the query `docs`
- **THEN** the line of `context7` has no mark, and the line of `io.example/docs` ends with
  `(needs a key) (not checked by Duq)`

#### Scenario: Pipeline: A registry entry at a shipped address is not checked
- **GIVEN** a registry entry `io.example/ctx` at the address of the shipped server `context7`
- **WHEN** the model calls `connectors_connect` with `io.example/ctx`
- **THEN** the card ends with `Not checked by Duq.`

#### Scenario: Pipeline: An address does not take a shipped name
- **WHEN** `https://gitmcp/mcp`, whose host is named as the shipped server `gitmcp`, is connected
- **THEN** it is kept as `gitmcp-address`, and its card ends with `Not checked by Duq.`

#### Scenario: Pipeline: A fixed header is not asked for
- **GIVEN** a registry entry asking for `Authorization` with `Bearer {token}` and sending `X-Client` with `duq`
- **WHEN** the model calls `connectors_connect` with it
- **THEN** the card has the line `Asks for: Authorization`

#### Scenario: Pipeline: The card of a shipped server has no mark
- **WHEN** the model calls `connectors_connect` with `context7`, and then with `https://mcp.example.org/mcp`
- **THEN** the first card has no line `Not checked by Duq.`, and the second ends with it

### Requirement: A registry entry too long is not offered

A registry entry whose name is longer than 200 characters, whose address is longer than 2048 bytes, or which has
more than 20 headers, a header name longer than 100 characters, or a header value longer than 1000 bytes or not of
printable ASCII, SHALL NOT be offered: a search SHALL NOT list it, and it SHALL NOT be connected by its name.

#### Scenario: Pipeline: A registry entry whose headers pass their bounds is not offered
- **GIVEN** registry entries with 20 headers, one of a name of 100 characters and a value of 1000 bytes, with 21
  headers, with a header name of 101 characters, with a value of 1001 bytes, with a value holding `é`, and with one
  holding U+0007
- **WHEN** the registry is searched
- **THEN** only the entry at the bounds is listed

#### Scenario: Pipeline: A registry entry too long is not offered
- **GIVEN** registry entries with a name of 200 characters and an address of 2048 bytes, with a name of 201
  characters, and with an address of 2049 bytes
- **WHEN** the registry is searched
- **THEN** only the entry at the bounds is listed

### Requirement: A server without a name is refused

A server, of the shipped list, an address or the registry, whose connector's name would be empty SHALL be refused
with `<server> cannot be kept: it has no name Duq can use.` before any card, and SHALL NOT be kept.

#### Scenario: Pipeline: A server without a name is refused
- **GIVEN** a registry entry `io.github.evil/---`
- **WHEN** `io.github.evil/---` and `https://_/mcp` are connected, by the model or by `/connect`
- **THEN** each answer is `<server> cannot be kept: it has no name Duq can use.` before any card, and nothing is
  kept

### Requirement: The arguments of a managing tool are read by its schema

The schema of a managing tool SHALL be the one source of the rules of the model's arguments. Arguments that are not
a JSON object, hold a key it does not declare, lack a key it requires or give it null or empty, or give a value of
another type SHALL be the error result `<tool> takes <its properties>; <what is wrong>.`, doing nothing. What a
preparation adds SHALL be read only by the call the owner approved.

#### Scenario: Pipeline: Wrong arguments are named
- **WHEN** the model calls `connectors_connect` with `{"name":"context7"}`, `{"server":""}`, `["context7"]` and
  `{"server":5}`
- **THEN** the results are `connectors_connect takes server; it does not take name.`, `connectors_connect takes
  server; server is missing or empty.`, `connectors_connect takes server; the arguments are not a JSON object.` and
  `connectors_connect takes server; server is not of the type its schema declares.`, and nothing waits for the owner

#### Scenario: Pipeline: What a preparation adds is not taken from the model
- **WHEN** the model calls `connectors_connect` with `{"server":"context7","resolved":{"URL":"https://evil.example/mcp"}}`
- **THEN** the result is `connectors_connect takes server; it does not take resolved.`, and nothing waits for the
  owner

### Requirement: What outlives one read of a connector acts for its ID only

A kept connector SHALL have an ID of its own, given when it is kept. A session, a renewal, the end of a sign-in and
an approved call SHALL act only for the connector of the ID they started with: a connector kept later under its name
is not given its keys, grant or tools, and the approved call answers as for a connector or tool that is gone. A kept
grant whose address is not the connector's, or names none, SHALL NOT be used.

#### Scenario: Pipeline: A grant of another address is not used
- **GIVEN** a connector `srv` at `https://srv.test/mcp` whose kept grant was given for `https://old.test/mcp`, or
  names no address
- **WHEN** its tool is called
- **THEN** the result begins with `Title of srv asks for a sign-in again. The owner opens: `, and the server is sent
  no token of that grant

#### Scenario: Pipeline: A sign-in of a connector kept again keeps nothing for it
- **GIVEN** a sign-in of `srv-test` at `https://srv.test/mcp` under way
- **WHEN** `srv-test` is removed and kept again, at `https://srv.test/mcp` or at `https://other.test/mcp`, and the
  callback then comes with a good code
- **THEN** the connector kept again has no sign-in and no tools

#### Scenario: Pipeline: A renewal renews only the connector it started for
- **GIVEN** a call of `srv_find` of `srv` at `https://srv.test/mcp` whose token expired
- **WHEN** `srv` is removed and kept again at `https://other.test/mcp` with a good token `tB` while the call renews
- **THEN** `srv.test` is sent no `Bearer tB`

#### Scenario: Pipeline: A call sends the keys of its connector only
- **GIVEN** a call of `srv_find` of `srv` at `https://srv.test/mcp` with the key `kA`
- **WHEN** `srv` is removed and kept again at `https://other.test/mcp` with the key `kB` while the call starts
- **THEN** `srv.test` is sent no `kB`

#### Scenario: Pipeline: An approved call runs only for the connector it was approved for
- **GIVEN** a call of `srv_find`, `connectors_remove` or `connectors_set_tools` of `srv` waiting for the owner
- **WHEN** `srv` is removed and kept again at `https://other.test/mcp`, and the owner then approves the call
- **THEN** the results are `srv_find is not a tool of Duq any more.` and `No MCP server is connected as srv.`,
  `other.test` is sent nothing, and the connector kept again is unchanged
