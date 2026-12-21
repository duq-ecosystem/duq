## MODIFIED Requirements

### Requirement: What a server sends is bounded

Duq SHALL keep at most `DUQ_CONNECTORS_TOOLS_LIMIT` tools of a server and leave out a tool whose description or
schema is longer than `DUQ_CONNECTORS_TEXT_LIMIT` bytes, naming what it left out; SHALL cut a call's result at the
last whole character within `DUQ_CONNECTORS_RESULT_LIMIT` bytes and say so; and SHALL fail a call whose response is
longer than `DUQ_CONNECTORS_BODY_LIMIT` bytes.

#### Scenario: Pipeline: Tools past the bounds are left out
- **GIVEN** the limits 2 and 100, and a server that lists `a`, `b` with a description of 200 bytes, `c` and `d`
- **WHEN** it is connected
- **THEN** `a` and `c` are kept, and the text ends with `Left out: b, d`

#### Scenario: Pipeline: A long result is cut
- **GIVEN** the limit 10 and a tool whose result is 25 bytes of ASCII
- **WHEN** it is called
- **THEN** the result is its first 10 bytes and `… (cut: the result was 25 bytes)`

#### Scenario: Pipeline: A response past the bound fails the call
- **GIVEN** the limit 1000 and a server whose response is longer
- **WHEN** a tool is called
- **THEN** the result is the error
  `<title> answered with more than 1000 bytes: the answer is longer than Duq reads`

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

## ADDED Requirements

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

`internal/connectors` SHALL name `ErrTooLarge`, whose text is `the answer is longer than Duq reads`, and
`ErrUnauthorized`, whose text is `the server asks for a sign-in`. The client of the servers SHALL wrap
`ErrTooLarge` as `answered with more than <n> bytes: <ErrTooLarge>`, and the manager SHALL tell it after the
connector's title, adding nothing.

#### Scenario: Pipeline: A response past the bound is too large with the bound
- **GIVEN** a client of the servers with the bound of 1000 bytes, and a server whose response is longer
- **WHEN** its tools are read
- **THEN** the error's text is `answered with more than 1000 bytes: the answer is longer than Duq reads`, and
  `errors.Is` finds `ErrTooLarge` in it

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
bounded by `http.MaxBytesReader`, a call and a request by `context.WithTimeout`, and a result is cut at a character
by `unicode/utf8`, all of the standard library.

#### Scenario: Pipeline: A response of exactly the bound is read
- **GIVEN** a client of the servers with the bound of 1000 bytes
- **WHEN** a server answers a response of 1000 bytes
- **THEN** the call returns the server's answer

### Requirement: The budget of connector-hardening

The capability SHALL have no lines of its own: its rules are lines of `internal/connectors/manager`,
`internal/connectors/mcp` and `internal/connectors/registry`, counted in the budgets of `external-connectors` and
`connector-sign-in`, and of `cmd/duq`, whose `public()`, the dialer's check over `code.dny.dev/ssrf`, is at most
12 lines of working code. Its tests are
counted with the tests of those packages.

#### Scenario: A change of a bound stays within the budget of its package
- **WHEN** a pull request that changes a rule of this capability is read before it is merged
- **THEN** its description gives the lines of working code of the package it changes before and after, and the
  after is not above that package's number in `external-connectors` or `connector-sign-in`
