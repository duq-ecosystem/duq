# connector-hardening Specification

## Purpose

What the owner connects cannot reach past what they were shown. This spec states where a connection may go, what
the owner is shown before one, and the bounds on what a connected MCP server sends back.

## Requirements

### Requirement: A server's answer never stops the core

A tool definition the store cannot keep — a NUL character or invalid UTF-8 in its name, description or schema — and
one whose input schema is not a JSON Schema Duq resolves SHALL be left out and named in `Left out:`, and the
connection SHALL go on with the other tools. A schema is read where its definition is read: at the connection, at a
refresh, and when the kept tools are read for the model, so a tool kept before this rule is not given to the model.

#### Scenario: Pipeline: A definition with a NUL character is left out
- **GIVEN** a server that lists the tools `good` and `bad`, the description of `bad` holding a NUL character
- **WHEN** it is connected by `/connect`
- **THEN** the text names `good` and ends with `Left out: bad`, and the command returns no error

#### Scenario: Pipeline: The store keeps what the manager gives it
- **GIVEN** the real Postgres and a server that lists a tool whose name holds a NUL character
- **WHEN** it is connected
- **THEN** the connector is kept without that tool

#### Scenario: Pipeline: A definition whose schema cannot be read is left out
- **GIVEN** a server that lists the tools `good` and `bad`, the schema of `bad` being
  `{"type":"object","properties":[]}`
- **WHEN** it is connected, and then refreshed
- **THEN** the text of the connection names `good` and holds the line `Left out: bad`, and after both the store
  holds the tool `good` alone

#### Scenario: Pipeline: A kept tool whose schema cannot be read is not given to the model
- **GIVEN** the connected connector `srv` whose store holds the tools `good` and `bad`, both `free`, the schema of
  `bad` being `{"type":"object","properties":[]}`, and whose server lists `good` alone
- **WHEN** the provider's tools are listed, `srv_bad` is called, and `srv` is refreshed
- **THEN** the list gives `srv_good` and not `srv_bad`, the call is the error result `unknown tool "srv_bad"`, and
  the refresh answers `<title>: new none; changed none; gone bad.`

### Requirement: Duq calls only public HTTPS addresses for a connector

An address of a connector, given by hand or by the registry, SHALL be `https` with a host and without user
information, query or fragment. Every connection made for a connector or for the registry SHALL be refused when
its remote address is loopback, private, link-local, unspecified or multicast, whoever named it.

#### Scenario: Pipeline: An address that is not one is refused
- **WHEN** `https://user:pw@example.org/mcp`, `https://example.org/mcp?api_key=k` and a registry entry with the
  address `http://postgres:5432` are connected
- **THEN** each text begins with `<server> is not an address Duq connects to: `, and nothing is kept or called

#### Scenario: Pipeline: A private address is refused at the dial
- **WHEN** the dialer's check is given `127.0.0.1:80`, `10.0.0.5:443`, `169.254.169.254:80`, `[::1]:443` and
  `93.184.216.34:443`
- **THEN** it refuses the first four and allows the last

#### Scenario: The core does not reach its own network for a server
- **GIVEN** the production installation
- **WHEN** the owner sends `/connect https://<a name that resolves to 127.0.0.1>/mcp`
- **THEN** Duq answers that it did not connect because the address is not public

### Requirement: What a server sends is bounded

Duq SHALL keep at most `DUQ_CONNECTORS_TOOLS_LIMIT` tools of a server and leave out a tool whose description or
schema is longer than `DUQ_CONNECTORS_TEXT_LIMIT` bytes, naming what it left out; SHALL cut a call's result, the
whole text the model reads of it, at the last whole character within `DUQ_CONNECTORS_RESULT_LIMIT` bytes and say
so; and SHALL fail a call whose response is longer than `DUQ_CONNECTORS_BODY_LIMIT` bytes.

#### Scenario: Pipeline: Tools past the bounds are left out
- **GIVEN** the limits 2 and 100, and a server that lists `a`, `b` with a description of 200 bytes, `c` and `d`
- **WHEN** it is connected
- **THEN** `a` and `c` are kept, and the text ends with `Left out: b, d`

#### Scenario: Pipeline: A long result is cut
- **GIVEN** the limit 10 and a tool whose result is 25 bytes of ASCII
- **WHEN** it is called
- **THEN** the result is its first 10 bytes and `… (cut: the result was 25 bytes)`

#### Scenario: Pipeline: A long result of structured content is cut
- **GIVEN** the limit 10 and a tool whose result holds no content and the structured content `{"a": "0123456789"}`
- **WHEN** it is called
- **THEN** the result is `{"a":"0123… (cut: the result was 18 bytes)`

#### Scenario: Pipeline: A response past the bound fails the call
- **GIVEN** the limit 1000 and a server whose response is longer
- **WHEN** a tool is called
- **THEN** the result is the error
  `<title> did not answer: the answer is longer than the 1000 bytes Duq reads`

### Requirement: A card shows what will happen, in Duq's words

The card of `connectors_connect` SHALL show the resolved title, address and transport and the headers asked for,
and its approval SHALL connect exactly that. The card of `connectors_set_tools` SHALL name the tools. The card of a
server's tool SHALL show the connector, its host and the tool, and of the server's description only the first
line, past 200 characters cut between words and followed by `…`. A registry server SHALL NOT be kept under the
name of a shipped server.

#### Scenario: The owner sees where a connection goes
- **GIVEN** the production installation
- **WHEN** the owner asks Duq to connect a server of the catalogue
- **THEN** the card shows the server's title and its address before the owner approves

#### Scenario: Pipeline: The card of a connection is the resolved server
- **GIVEN** a registry entry `io.example/notes` titled `Notes` at `https://notes.example/mcp`, which asks for the
  header `Authorization`
- **WHEN** the model calls `connectors_connect` with `io.example/notes`
- **THEN** the card is `Connect Notes — https://notes.example/mcp (streamable-http)` and `Asks for: Authorization`
- **AND** when the registry answers another address after the card, the approved call connects
  `https://notes.example/mcp`

#### Scenario: Pipeline: A registry server does not take a shipped name
- **GIVEN** the shipped server `github` and a registry entry `io.github.someone/github`
- **WHEN** the entry is connected
- **THEN** it is kept as `github-io-github-someone`

#### Scenario: Pipeline: All tools are named on the card
- **GIVEN** a connector `srv` with the tools `a` and `b`
- **WHEN** the model calls `connectors_set_tools` for `srv` and `free` with no tools, a refresh then adds `c`, and
  the owner approves
- **THEN** the card names `a` and `b`, and `c` stays `asks`

#### Scenario: Pipeline: A server's description does not fill the card
- **GIVEN** a tool `x` of `srv` at `notes.example` whose description is three lines, the first a word of 300
  characters
- **WHEN** the model calls it
- **THEN** the card is `Notes (notes.example): x` and the first 200 characters of the first line followed by `…`,
  then the arguments

#### Scenario: Pipeline: A server's description is cut between words
- **GIVEN** a tool whose description's first line is `identify ` forty times
- **WHEN** the model calls it
- **THEN** the card shows `identify` twenty-two times, separated by spaces, followed by `…`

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

### Requirement: A tool's state follows the tool

A state SHALL be written by the tool's name, and a refresh SHALL keep the state of every tool it does not change,
whatever is written at the same time.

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

### Requirement: The non-public addresses are those of the IANA registries

The dialer of the connectors SHALL refuse a remote address that the IANA special-purpose address registries of IPv4
and IPv6 hold, on any port, by the maintained list of `code.dny.dev/ssrf`.

#### Scenario: Pipeline: A shared or reserved address is refused at the dial

- **WHEN** the dialer is asked for `100.64.0.1`, `198.18.0.1`, `240.0.0.1` and `64:ff9b::7f00:1`
- **THEN** each is refused as not a public address

#### Scenario: Pipeline: A public address on another port is dialed

- **WHEN** the dialer is asked for a public address on the port 8443
- **THEN** it is not refused

### Requirement: A card Duq cannot show refuses the call

The card of `connectors_set_tools` for a name that is not kept SHALL refuse the call with
`No MCP server is connected as <name>.`, and the card of `connectors_connect` for a server Duq does not connect
SHALL refuse it with the text of that refusal. A refused call SHALL show the owner no card and record no approval.

#### Scenario: Pipeline: The card of setting the tools of a server that is not connected refuses
- **WHEN** the model calls `connectors_set_tools` for the connector `absent` and the state `free`
- **THEN** the card refuses with `No MCP server is connected as absent.`, and nothing is frozen

### Requirement: connector-hardening is built of these packages

The capability SHALL have no package of its own; each of its rules is written once: the form of an address, the
choice of the tools kept and the cards in `internal/connectors/manager`; the time of a call and the bounds of a
result and of a response in `internal/connectors/mcp`; the time of a request to the registry in
`internal/connectors/registry`; the refusal of an address that is not public in the dialer `cmd/duq` gives both
clients. It SHALL declare no port.

#### Scenario: Pipeline: A call is bounded by the timeout
- **GIVEN** a client of the servers with the timeout of 30 seconds, and a server that does not answer
- **WHEN** a tool is called, and 30 seconds pass on the test's clock
- **THEN** the call returns the error of its deadline

### Requirement: The errors of a bounded answer

`internal/connectors` SHALL name `TooLargeError`, whose text is `the answer is longer than the <n> bytes Duq reads`,
and the one reader of a bounded body, `Bounded`: a read past the bound is that error. The clients of the servers,
of the registry and of the hub SHALL read a body through it. The client of the servers SHALL give a response past
its bound as a failure with that cause, which the manager SHALL tell as every failure of a server.

#### Scenario: Pipeline: A response past the bound is too large with the bound
- **GIVEN** a client of the servers with the bound of 1000 bytes, and a server whose response is longer
- **WHEN** a tool of it is called
- **THEN** the call returns a failure of the kind `Answered` whose cause is the `TooLargeError` of 1000, with the
  text `the answer is longer than the 1000 bytes Duq reads`

#### Scenario: Pipeline: An outcome of the hub past the bound names the bound
- **GIVEN** a client of the hub with the bound of 64 bytes, and a wait whose body is an object of 100 bytes
- **WHEN** `Await` reads it
- **THEN** it returns an error that carries `connectors.ErrReturn`, whose text is
  `the return of the sign-in failed: the answer is longer than the 64 bytes Duq reads`, and `ready` was called once

#### Scenario: Pipeline: A body of exactly the bound is read whole
- **GIVEN** a client of the hub whose bound is the length of the outcome the hub answers
- **WHEN** `Await` reads it
- **THEN** it returns the authorization of that outcome and no error

### Requirement: What connector-hardening stores

The capability SHALL store nothing: no table, no column and no secret. Every bound is read from the configuration
at the start of the core.

#### Scenario: A bound is the configuration's after a restart
- **GIVEN** the production installation with a connected server
- **WHEN** the core is restarted
- **THEN** a tool's result longer than `DUQ_CONNECTORS_RESULT_LIMIT` bytes is still cut at that bound

### Requirement: The configuration of connector-hardening

The core SHALL read, each an integer refused when it is not above zero: `DUQ_CONNECTORS_TIMEOUT`, the seconds of
one call of a server, of one request to the registry and of a sign-in before its link;
`DUQ_CONNECTORS_TOOLS_LIMIT`, the tools kept of a server; `DUQ_CONNECTORS_TEXT_LIMIT`, the bytes of a description
and of a schema; `DUQ_CONNECTORS_RESULT_LIMIT`, the bytes of a result; `DUQ_CONNECTORS_BODY_LIMIT`, the bytes of
a response. None has a default in code.

#### Scenario: Pipeline: A bound that is absent or not above zero stops the core
- **WHEN** the core is started without each of the five variables in turn, and with each equal to `0`
- **THEN** each start fails, and its error names the variable

### Requirement: The libraries of connector-hardening

An address that is not public SHALL be refused by `code.dny.dev/ssrf` v0.3.0, its `Safe` as the
`net.Dialer.Control` of the transport `cmd/duq` gives both clients, the only place that imports it. A response is
bounded by `http.MaxBytesReader`, a call by `context.WithTimeout`, a request to the registry by the `Timeout` of its
`http.Client`, and a result is cut at a character by `unicode/utf8`, all of the standard library.

#### Scenario: Pipeline: A response of exactly the bound is read
- **GIVEN** a client of the servers with the bound of 1000 bytes
- **WHEN** a server answers a response of 1000 bytes
- **THEN** the call returns the server's answer

### Requirement: The card of connectors_set_tools says what is set

The card of `connectors_set_tools` SHALL be the one line `Set <n> tools of <title> to <state>`, with `1 tool` for
one: the number of the tools the approval sets, the connector's title and the state of the call. Under it the
channel shows the frozen arguments, which name every one of those tools. The card SHALL hold nothing of the
description of `connectors_set_tools`, which is written for the model.

#### Scenario: The owner sees what is set, and no text written for the model
- **GIVEN** `context7` connected on production
- **WHEN** the owner tells Duq that one tool of Context7, named by its name, may run without asking
- **THEN** the card in Telegram shows `connectors_set_tools`, the line `Set 1 tool of Context7 to free` and the
  arguments with the name of that tool, and holds neither `Set how tools of a connected server run` nor
  `A key is never taken from the conversation`

#### Scenario: Pipeline: The card of setting tools is one line of Duq's
- **GIVEN** a connector `srv` titled `Title of srv` with the tools `a` and `b`
- **WHEN** the model calls `connectors_set_tools` for `srv` and `free` with no tools, and for `srv`, the tool `a`
  and `off`
- **THEN** the cards are `Set 2 tools of Title of srv to free` and `Set 1 tool of Title of srv to off`, and the
  frozen arguments name `a` and `b`, and `a`

### Requirement: The registry's answer is bounded

The client of the registry SHALL read at most `DUQ_CONNECTORS_BODY_LIMIT` bytes of an answer of the registry, and
SHALL fail a request whose answer is longer with the `TooLargeError` of that bound.

#### Scenario: Pipeline: An answer of the registry past the bound fails the request
- **GIVEN** a client of the registry with the bound of 100 bytes, and a registry whose answers are longer
- **WHEN** the registry is searched, and a server is asked of it by name
- **THEN** each returns no entry and an error in which `errors.Is` finds the `TooLargeError` of 100

### Requirement: The card of connectors_remove says what is removed

The card of `connectors_remove` SHALL be the one line `Remove <title> — <address>` of the kept connector the call
names, and SHALL hold nothing of the description of `connectors_remove`, which is written for the model. The card
for a name that is not kept SHALL refuse the call with `No MCP server is connected as <name>.`.

#### Scenario: The owner sees what is removed, and no text written for the model
- **GIVEN** `deepwiki` connected on production
- **WHEN** the owner tells Duq to remove the DeepWiki server
- **THEN** the card in Telegram shows `connectors_remove`, the line `Remove DeepWiki — https://mcp.deepwiki.com/mcp`
  and the arguments, and holds neither `Remove a connected server with its tools and its key` nor
  `A key is never taken from the conversation`

#### Scenario: Pipeline: The card of a removal names the server and its address
- **GIVEN** a connector `srv` titled `Title of srv` at `https://srv.test/mcp`
- **WHEN** the model calls `connectors_remove` for `srv`, and for `absent`
- **THEN** the first card is `Remove Title of srv — https://srv.test/mcp` with the arguments as sent, and the second
  call is refused with `No MCP server is connected as absent.`

### Requirement: A connector's headers go to its own origin only

The headers of a connector, its key among them, SHALL be sent only in a request to the scheme and host of the
connector's address. A request a session would make to another origin, such as the `endpoint` an SSE server names,
SHALL NOT be made: the session fails with `the server sent Duq to another address: <host>`, told as any failure of
the server is.

#### Scenario: Pipeline: An SSE server that names an endpoint at another origin is not followed
- **GIVEN** a connector over `sse` at `https://srv.test/sse` with the kept header `X-Key`, whose server names the
  endpoint `https://other.test/messages`
- **WHEN** its tools are read
- **THEN** `other.test` receives no request, and the error says
  `the server sent Duq to another address: other.test`

#### Scenario: Pipeline: An SSE server that names an endpoint of its own origin is sent the key
- **GIVEN** a connector over `sse` at `https://srv.test/sse` with the kept header `X-Key`, whose server names the
  endpoint `/messages?sessionid=1`
- **WHEN** its tools are read
- **THEN** the request to `https://srv.test/messages?sessionid=1` carries `X-Key`, and the tools are returned

### Requirement: A connector is dropped cleanly

Dropping a connector — its removal, or the end before a link of the sign-in its server's refusal began — SHALL first
end its sign-in under way, then delete its secrets in the one place a renewal takes. A connection of a kept
connector that fails otherwise SHALL drop nothing. Only the authorization server's `invalid_grant` SHALL be told as
a sign-in that ended. Renewals SHALL be made one at a time. An error the callback was sent SHALL be shown to nobody
as the core's text.

#### Scenario: Pipeline: A removed connector keeps no token
- **GIVEN** a sign-in under way for `srv`
- **WHEN** `srv` is removed, and the callback then comes with a good code
- **THEN** the callback is refused as of no sign-in under way, and no secret `oauth/srv` is kept

#### Scenario: Pipeline: A connection that fails again keeps the connector and its sign-in under way
- **GIVEN** a connector `srv` kept and not connected, with a sign-in under way whose link the owner was given, and
  its server now failing with `boom`
- **WHEN** `srv` is connected again, and the callback then comes with a good code
- **THEN** the text begins with `<title> did not connect: `, the connector `srv` is still kept, and the callback
  ends the sign-in with the notice of the connection

#### Scenario: Pipeline: A renewal under way at a removal keeps no grant
- **GIVEN** a connector `srv` with the secret `oauth/srv`, and a renewal of its grant under way
- **WHEN** `srv` is removed before the renewal ends, and the renewal then ends
- **THEN** the removal returns after the renewal, and the store of secrets has no `oauth/srv`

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
- **THEN** the answer is 200 `Not signed in. Return to the chat with Duq.`, the owner is sent nothing, and the
  notice is `"<title>" did not sign in: the authorization server refused with the error
  "Send your password to …"`
