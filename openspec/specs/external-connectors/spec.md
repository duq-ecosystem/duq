# external-connectors Specification

## Purpose

The owner tells Duq in words to connect an MCP server, and Duq finds it in a catalogue, connects it after the owner's
confirmation and uses its tools. This spec states how a server is found and connected, where its key goes, how its
tools are given to the model and run, and what is kept.

## Requirements

### Requirement: The owner tells Duq how each tool runs

Every tool a connected server lists SHALL run as `asks` until the owner decides otherwise. The model SHALL be given
`connectors_set_tools`, a tool with consequences that sets the tools it names, or every tool the server lists when
it names none, to `asks`, `free` (runs at once) or `off` (not given to the model), and answers
`<title>: <n> tools set to <state>.`, with `1 tool` when it set one. A decision SHALL survive a restart.

#### Scenario: Duq frees a server's tools on the owner's word
- **GIVEN** `context7` connected on production
- **WHEN** the owner tells Duq that the tools of Context7 may run without asking, and approves the card of
  `connectors_set_tools`
- **THEN** `/connectors` shows the tools of `context7` as `free`

#### Scenario: The owner sets one tool by a command
- **GIVEN** `context7` connected on production, and `<tool>` the name of one of its tools as `/connectors` shows it
- **WHEN** the owner sends `/connectors context7 <tool> asks`
- **THEN** Duq replies `Context7: 1 tool set to asks.`

#### Scenario: Pipeline: Tools are set by name, and all at once
- **GIVEN** a connector `a` whose server lists the tools `x`, `y` and `z`, with no decision
- **WHEN** `connectors_set_tools` is called for `a` with the tools `x` and the state `off`, then with no tools and
  the state `free`
- **THEN** `x` is `off` and the others `asks` after the first call, and all three are `free` after the second

#### Scenario: Pipeline: The number of the tools set is told with its noun
- **GIVEN** a connector `a` titled `A` whose server lists `x`, `y` and `z`, and a connector `b` titled `B` whose
  server lists no tool
- **WHEN** `connectors_set_tools` is called for `a` with the tool `x` and the state `off`, for `a` with no tools
  and the state `free`, and for `b` with no tools and the state `free`
- **THEN** the texts are `A: 1 tool set to off.`, `A: 3 tools set to free.` and `B: 0 tools set to free.`

#### Scenario: Pipeline: An unknown connector, tool or state is named
- **GIVEN** a connector `a` titled `A` whose server lists the tool `x`
- **WHEN** `connectors_set_tools` is called for the connector `b`, for the tool `y` of `a`, and for `a` with the
  state `loud`, in turn
- **THEN** the texts are `No MCP server is connected as b.`, `A has no tool y.` and
  `There is no state loud: a state is asks, free or off.`, and no state is kept

### Requirement: A second address of a host is another server

A server the owner gives by an https address SHALL be named so that its name is not the name of a kept connector at
another address or of a shipped server. A connection whose name a kept connector holds at another address SHALL be
refused with a text that names the kept connector.

#### Scenario: Pipeline: An address of a connected host gets its own name

- **WHEN** a connector is kept at an https address, and the owner connects another address of the same host
- **THEN** the second server is resolved under another name, and the kept connector is not answered as connected

#### Scenario: Pipeline: An approved connection does not become another connector

- **WHEN** a connection is approved for a connector whose name is now kept at another address
- **THEN** Duq answers that the name is connected at another address, and connects nothing

#### Scenario: The owner connects a second address of a connected host

- **WHEN** the owner asks Duq to connect another https address of a host one connector is connected at, and approves
- **THEN** Duq does not answer that the server is already connected

### Requirement: The model searches the catalogue

The model SHALL be given `connectors_search`. Its text SHALL hold a line `<name> — <title>: <description>` for every
shipped server that is not kept, then, for a query that is not empty, one for every active server of the MCP
Registry at `DUQ_MCP_REGISTRY_URL` with a `streamable-http` or `sse` remote or a package Duq runs, ending with
` (needs a key)` when a value is asked of the owner. A registry that fails SHALL be the line
`The registry did not answer: <cause>`.

#### Scenario: Duq finds a server in the registry
- **WHEN** the owner asks Duq what MCP servers there are for a subject of the registry
- **THEN** the model's reply in the journal holds a call of `connectors_search`, and the answer names servers of the
  registry

#### Scenario: Pipeline: The search tells the shipped servers first and the registry's after
- **GIVEN** the shipped servers `context7` and `deepwiki`, `deepwiki` connected, and a registry that returns one
  entry whose only package is of the type `oci` and one, `io.example/docs`, with a `streamable-http` remote and a
  required header with no value
- **WHEN** `connectors_search` is called with the query `docs`
- **THEN** its text has the line of `context7`, which ends with its description, then the line of `io.example/docs`,
  which ends with `(needs a key) (not checked by Duq)`, and no other

#### Scenario: Pipeline: A search that finds nothing says so
- **GIVEN** every shipped server connected and a registry that returns nothing for `zzz`
- **WHEN** `connectors_search` is called with the query `zzz`
- **THEN** its text is `Nothing found for "zzz".`

#### Scenario: Pipeline: A search tells a registry that did not answer
- **GIVEN** the shipped server `context7`, not connected, and a registry that answers 503
- **WHEN** `connectors_search` is called with the query `docs`
- **THEN** its text is the line of `context7`, then
  `The registry did not answer: the registry answered 503 Service Unavailable`, and the call returns no error

#### Scenario: Pipeline: A registry entry without a title is told by its name
- **GIVEN** a registry entry `io.example/docs` with a remote and no title
- **WHEN** `connectors_search` is called with the query `docs`
- **THEN** its line is `io.example/docs — io.example/docs: <description> (not checked by Duq)`

### Requirement: An address names its transport

An `https://` address that is neither a shipped server's nor a registry server's SHALL be proposed over `sse` when
its path ends in `/sse`, and over `streamable-http` otherwise; its card SHALL name that transport. Once connected,
a `streamable-http` address whose server presents a valid A2A Agent Card at `/.well-known/agent-card.json` SHALL be
kept with the transport `a2a`.

#### Scenario: Pipeline: An address is connected over the transport its path names
- **WHEN** `connectors_connect` is called with `https://srv.test/sse` and with `https://srv.test/mcp`
- **THEN** the cards end with `(sse)` and `(streamable-http)`, and each server's tools are read over that transport

### Requirement: A connector's name is made from the server's

A connector's name SHALL be the host of an address, or the part of a registry name after its last slash: in lower
case, every run of characters outside `a-z0-9` turned into one dash, no dash at its ends, at most 24 characters;
`connectors` and `remove` get `-mcp` after them. When that name is empty, or a shipped server or a connector kept
at another address has it, the name SHALL be made of it, a dash and the path of the address or the part of the
registry name before the slash.

#### Scenario: Pipeline: A name is made of a registry name or of a host
- **WHEN** the names of `com.example/My_Docs.Server`, `io.example/a-very-long-server-name-of-docs`, the host
  `mcp.deepwiki.com` and the hosts `connectors`, `refresh` and `remove` are made
- **THEN** they are `my-docs-server`, `a-very-long-server-name`, `mcp-deepwiki-com`, `connectors-mcp`, `refresh`
  and `remove-mcp`

#### Scenario: Pipeline: A taken name gets the second part after a dash
- **WHEN** the second name of the registry entry `io.github.someone/github` is made, and a connector `srv-test`
  is kept at another address when `https://srv.test/mcp` is connected
- **THEN** the names are `github-io-github-someone` and `srv-test-mcp`

#### Scenario: Pipeline: A server without a name of its own takes the second or is refused
- **WHEN** the registry entries `io.example/_` and `_/-` are connected
- **THEN** the first is kept as `io-example`, and the text of the second is
  `_/- did not connect: _/- has no name Duq can give it`, and it is not kept

### Requirement: A server connected by its address has the name it gives itself

A connector named by the host of its address SHALL, once its server is connected, have the name and the title the
server gives itself, the name made as any other and standing for a title the server does not give. A server of the
catalogue whose address each user has SHALL then have its title there. The connector SHALL keep the name of the host
when that name is empty, another connector or a server the catalogue has at an address has it, or the catalogue does
not answer.

#### Scenario: Pipeline: A server connected by its address has the name it gives itself
- **GIVEN** the server at `https://srv.test/mcp`, which calls itself `own`, titled `Own Notes`
- **WHEN** it is connected by its connection link
- **THEN** the text begins with `Own Notes is connected as own with`, and connecting its address again answers
  `Own Notes is already connected.`
- **AND** a server without a name, or with one that another connector has, is connected as `srv-test`

### Requirement: A connection that fails is told with its cause

A connection that fails SHALL answer `<server> did not connect: <cause>` for a name the
registry does not hold, a server Duq neither reaches nor runs or one with no name, and `<title> did not connect:
<cause>` for a server whose tools cannot be read. A name kept at another address after the card SHALL be refused with
`<name> is connected at another address: <address>.`.

#### Scenario: Pipeline: A server that fails is told with its cause
- **GIVEN** a server whose tools cannot be read, with the error `boom`
- **WHEN** it is connected
- **THEN** the text is `<title> did not connect: calling "tools/list": boom`, and no connector is kept

#### Scenario: Pipeline: A server the registry does not know or Duq cannot reach is told
- **GIVEN** a registry that does not hold `io.example/none` and holds `io.example/local` whose only
  package is of the type `oci`
- **WHEN** each is connected
- **THEN** the texts begin with `io.example/none did not connect: ` and are
  `io.example/local did not connect: io.example/local has neither an address Duq connects to nor a package Duq runs`,
  and nothing is kept

#### Scenario: Pipeline: A name kept elsewhere after the card is told with its address
- **GIVEN** the card of `connectors_connect` for `https://srv.test/mcp`, and a connector `srv-test` kept at
  `https://srv-test.test/mcp` after the card
- **WHEN** the approved call runs
- **THEN** the result is `srv-test is connected at another address: https://srv-test.test/mcp.`, and `srv-test`
  keeps its tools and their states

### Requirement: The managing tools take only their own arguments

The provider SHALL list `connectors_search`, `connectors_list`, `connectors_connect`, `connectors_set_tools` and
`connectors_remove`, in this order, with consequences on `connectors_connect`, `connectors_set_tools` and
`connectors_remove` only. A call whose arguments are not an object, hold a key the tool does not take, or lack or
leave empty a required one SHALL do nothing and answer with a text that begins with `<tool>: ` and names what is
wrong.

#### Scenario: Pipeline: The managing tools carry their marks
- **WHEN** the tools are listed with no connector
- **THEN** the list is `connectors_search`, `connectors_list`, `connectors_connect`, `connectors_set_tools`,
  `connectors_remove`, with consequences on `connectors_connect`, `connectors_set_tools` and `connectors_remove`
  only

#### Scenario: Pipeline: A call with wrong arguments does nothing and names them
- **WHEN** `connectors_connect` is called with `{"name":"context7"}`, with `{"server":""}` and with `["context7"]`
- **THEN** each text begins with `connectors_connect: `, the first names `name`, and neither the registry nor a
  server is asked

### Requirement: A server's key is asked of the owner

For a server that declares a required header whose value is empty or holds one `{placeholder}`, marked secret or
not, connecting SHALL keep the connector, ask the server nothing, send the owner `<title> needs a key: <the
header's description>` with the client's button, and answer `<title> needs a key. Duq showed the owner where to
give it.`. Several such headers SHALL be asked for in turn. `/key` for a connector that waits for no key SHALL be answered `Nothing asks for a key.`.

#### Scenario: Pipeline: A server of the registry that needs a key waits for it
- **GIVEN** a registry entry whose required header `Authorization`, not marked secret, declares `Bearer {api_key}`
- **WHEN** it is connected
- **THEN** the text is `<title> needs a key. Duq showed the owner where to give it.`, the owner is sent
  `<title> needs a key: <description>` with the button of the client, the server is asked nothing, and
  `/connectors` shows the connector with `waits for a key`

#### Scenario: Pipeline: Every waiting header is asked for in turn
- **GIVEN** a waiting connector with the required headers `X-User` and `X-Key`, both without a value
- **WHEN** the owner sends `/key <name> u`, then `/key <name> k`
- **THEN** the first answer asks for the key of `X-Key`, and the second is the text of the connection, the tools
  read with both headers

#### Scenario: Pipeline: A key nobody asked for is refused
- **WHEN** the owner sends `/key nothing abc`
- **THEN** the owner is sent `Nothing asks for a key.`, and no secret is kept

### Requirement: A server that offers no sign-in is asked for by its key

A server not kept that answers 401, offers no sign-in and declares no header SHALL be connected as one that declares
the required header `Authorization` of the value `Bearer {token}` and the description
`The token the server lets Duq in with`. Any other that answers 401 and offers no sign-in SHALL be answered
`<title> did not let Duq in: it wants a key Duq does not have.`.

#### Scenario: Pipeline: An address that offers no sign-in asks the owner for its key
- **GIVEN** the servers `https://srv.test/mcp` and `https://srv.test/sse`, neither in a list, that answer 401 and offer
  no sign-in
- **WHEN** each is connected, given a key it refuses, connected again and given its key `t1`
- **THEN** the texts are `srv.test needs a key: The token the server lets Duq in with. The owner sends: /key srv-test
  <key>`, `srv.test did not let Duq in: it wants a key Duq does not have.`, the first again, and the text of the
  connection, and the server was sent `Authorization: Bearer t1`

### Requirement: The key is kept past the model
`GiveKey` of `ClientService` and `/key <name> <key>`, which SHALL offer `command.Keeper` and whose key is every word
after the name, SHALL keep the value of the first waiting header in the secret of the connector and finish the
connection. The journal SHALL be given the name and the connector's identity; with nothing waiting, the name; else no
word. The key SHALL NOT reach the journal, the model or `connectors`. Only a server's refusal after it SHALL drop
connector and secret.

#### Scenario: A server with a key is connected
- **WHEN** the owner asks Duq to connect a server of the registry that declares a required header with a
  placeholder, approves the card, presses the button Duq sends, and gives the key in the client
- **THEN** the client shows the server connected with its tools
- **AND** the journal holds no event with the key

#### Scenario: A key with a space is given
- **GIVEN** a server kept on the production installation that waits for a key
- **WHEN** the owner sends `/key <name> <word> <word>`
- **THEN** Duq answers with the text of the connection, or with the server's own refusal of the key, and not with
  the usage of `/key`
- **AND** the journal holds no event with either word

#### Scenario: Pipeline: The key fills the declared value
- **GIVEN** a waiting connector `srv` whose required header `Authorization` declares the value
  `Bearer {token}`
- **WHEN** the owner sends `/key srv abc`
- **THEN** the secret `connector/srv` holds `Authorization` equal to `Bearer abc`, the tools are read with it, and
  the owner is sent the text of the connection
- **AND** the words the journal is given are `srv` and the identity of the connector, and not `abc`

#### Scenario: Pipeline: A key of several words is kept whole
- **GIVEN** a waiting connector `srv` whose required header `Authorization` has no value
- **WHEN** the owner sends `/key srv Bearer abc def`
- **THEN** the secret `connector/srv` holds `Authorization` equal to `Bearer abc def`, the owner is sent the text of
  the connection, and the words the journal is given are `srv` and the identity of the connector

#### Scenario: Pipeline: The key is kept when the message is handed over
- **GIVEN** a waiting connector `srv` whose required header `Authorization` has no value
- **WHEN** `Keep` of the command `key` is called with `srv` and `abc`, and `Run` is not called
- **THEN** the secret `connector/srv` holds `Authorization` equal to `abc`, the server was asked nothing, and
  `Keep` returned `srv` and the identity of the connector

#### Scenario: Pipeline: A key nothing waits for is not kept
- **GIVEN** a connected connector `srv` and no connector `other`
- **WHEN** `Keep` of the command `key` is called with `srv` and `abc`, then with `other` and `abc`, and `Run` with
  the words each returned
- **THEN** `Keep` returned `srv`, then `other`, no secret holds `abc`, and both are answered
  `Nothing asks for a key.`

#### Scenario: Pipeline: A connection that fails after the key keeps neither the connector nor its key
- **GIVEN** a waiting connector `srv` whose server refuses the key and cannot be signed in to
- **WHEN** the owner sends `/key srv abc`
- **THEN** the text begins with `<title> did not sign in: `, and neither the connector `srv` nor the secret
  `connector/srv` is kept

#### Scenario: Pipeline: A server that cannot be reached after the key keeps the connector and its key
- **GIVEN** a waiting connector `srv` whose server cannot be reached
- **WHEN** the owner sends `/key srv abc`
- **THEN** the text begins with `<title> did not connect: `, and the connector `srv` and the secret `connector/srv`,
  which holds the key, are kept

#### Scenario: Pipeline: A key whose command is run again goes on with the connection
- **GIVEN** a waiting connector `srv` whose key was kept by `Keep`, which returned `srv` and its identity
- **WHEN** `Run` of the command `key` is called twice with those words
- **THEN** the first answers with the text of the connection, the second `<title> is already connected.`, and the
  secret `connector/srv` holds the key once, as the value of `Authorization`

### Requirement: The list tells what every connector waits for

`connectors_list` SHALL answer `No MCP server is connected.` when none is kept, else, by name, a line
`<name> — <title>, <address>`, then `  <tool>: <state>` for every tool Duq offers of it, `asks` without a decision.
The address of a package server is `runs beside Duq: <type> <identifier> <version>`. One not connected SHALL end its
line with `, waits for a key`, else `, waits for a sign-in` when a link is kept, else `, not connected`; one whose
server fails, with `, did not answer: <cause>`.

#### Scenario: Pipeline: The list names every connector with its tools and states
- **GIVEN** the connector `a` whose server lists `x`, `y` and `z`, `x` set to `free` and `y` to `off`, and the
  connector `b` that waits for a key
- **WHEN** `connectors_list` is called
- **THEN** its text is `a — <title>, <address>`, `  x: free`, `  y: off`, `  z: asks` and
  `b — <title>, <address>, waits for a key`, one per line

#### Scenario: Pipeline: The list claims a sign-in only while its link is kept
- **GIVEN** the kept connector `srv`, titled `Srv`, that asks no key, whose connection ended with
  `Srv did not connect: ` and a cause because its server cannot be reached
- **WHEN** the connectors are listed, and again once the store holds the link of a sign-in for `srv`
- **THEN** the lists are `srv — Srv, https://srv.test/mcp, not connected` and
  `srv — Srv, https://srv.test/mcp, waits for a sign-in`

#### Scenario: Pipeline: The list tells a server that does not answer
- **GIVEN** the connected connector `a` titled `A` at `https://a.test/mcp`, whose server fails with `boom`
- **WHEN** `connectors_list` is called
- **THEN** its text is one line that begins with `a — A, https://a.test/mcp, did not answer: `

#### Scenario: Pipeline: The list names the package of a package server
- **GIVEN** the connected connector `notes` titled `Notes`, of the npm package `@example/notes` `1.2.0`, whose server
  lists no tool
- **WHEN** `connectors_list` is called
- **THEN** its text is `notes — Notes, runs beside Duq: npm @example/notes 1.2.0`

### Requirement: The packages of external-connectors import only what they are allowed

Besides the standard library: `internal/connectors` SHALL import `internal/tools` only; the manager
`internal/connectors`, `internal/command`, `internal/secrets`, `internal/tools`, `internal/toolschema` and
`github.com/cenkalti/backoff/v5`;
`postgres` `internal/connectors` and `pgx`; `mcp` `internal/connectors`, `internal/tools`, `internal/version`, the
MCP Go SDK and `golang.org/x/oauth2`; `registry` `internal/connectors`; `connectorstest` `internal/connectors` and
`internal/tools`.

#### Scenario: Pipeline: The import rules of the connectors hold
- **WHEN** `golangci-lint run` checks the repository
- **THEN** `depguard` reports nothing for the files under `internal/connectors`, each package under a strict list
  that allows exactly the imports above

### Requirement: The adapters of the connectors are imported by the composition root alone

`internal/connectors/manager`, `internal/connectors/a2a`, `internal/connectors/mcp` and `internal/connectors/registry`
SHALL be imported only by `cmd/duq` (and `manager` by `internal/client` tests); `internal/connectors/postgres` only by
`cmd/duq` and `test/integration`; `internal/connectors/connectorstest` only by test files. No package under
`internal/connectors` SHALL import another one of them but `internal/connectors`.

#### Scenario: Pipeline: No package but the composition root imports an adapter of the connectors
- **WHEN** `golangci-lint run` checks the repository
- **THEN** `depguard` reports nothing: the strict list of no package but `cmd/duq` allows the manager, the clients
  of the servers or the client of the registry, and `connectorstest` is allowed to test files only

### Requirement: The port connectors.Store

`connectors.Store` SHALL keep the connectors, and nothing a server says of a tool. `Add`, `Get` and `SetSignIn` are
as `connector-identified` left them. `Remove` deletes the connector given with the decisions about its tools and
with the secrets the store of secrets keeps for its identity, as one change; one that is gone is no error. `List`
returns all by name, each with the owner's decisions about its tools by the tool's name, as one read.

#### Scenario: Pipeline: The store of connectors keeps its contract in memory
- **WHEN** the contract suite of `connectorstest` runs against the store in memory and the store of secrets it
  offers
- **THEN** every case passes: a connector added is returned with an identity and read back with it, not connected,
  a taken name returns the first connector as it was, the list is by name with the decisions of each connector, a
  removed connector is `ErrNotFound` by its name and its removal again is no error, a connector added under the
  name of a removed one has another identity and no decision and is not removed by the removal of the first, a
  connector added with a link is kept without it, a link set is returned and listed until it is set to none, a
  second link set while one is held returns the first and leaves it held, a link set for a removed connector is
  `ErrNotFound` and leaves the connector kept under its name without one, a connector marked connected is listed
  connected with no link, a state set for names is listed for each, a state set again replaces the first, a
  mark and a state set for a removed connector are `ErrNotFound` and leave the connector kept under its name as it
  was, the two secrets of a kept connector each read their own value and deleting one leaves the other, a removed
  connector leaves neither of its secrets and leaves a secret of another connector and one of no connector as they
  were, and a secret put for a removed connector is `secrets.ErrNoConnector` and is not kept

#### Scenario: Pipeline: The stores of connectors and of secrets keep their contracts on Postgres
- **GIVEN** the tables as the migrations leave them
- **WHEN** the contract suite of `connectorstest` runs against the adapters of Postgres of the two ports on one
  database, and the contract suite of `secretstest` against the adapter of the store of secrets
- **THEN** every case of both passes

### Requirement: The port connectors.Servers

`Tools`, `Call` and `SignIn` (`connector-sign-in`) of `connectors.Servers` SHALL each return one of three: the
result; a `connectors.Failure` with its cause, `Refused` for a 401 and not `Refused` for any other answer Duq cannot
go on with and for none; or an error, Duq's own failure, a session without any exchange included. The
cause of a response past the bound SHALL be a `TooLargeError`. An error another requirement names for what a server
did is that cause.

#### Scenario: Pipeline: The client of the servers names what a server answered
- **WHEN** the client of `internal/connectors/mcp` reads the tools of a server of two pages, of one that answers
  401, and of one whose response is past the bound
- **THEN** it returns the tools of both pages, sent the server's headers; a failure that is `Refused`; and a
  failure that is not `Refused` whose cause is the `TooLargeError` of the bound

#### Scenario: Pipeline: The servers in memory and the client of the servers keep one contract
- **WHEN** the suite of the port `Servers` of `connectorstest` runs against the servers in memory and against the
  client of `internal/connectors/mcp` over a server of the test
- **THEN** every case passes for both: the tools a server lists are returned, in a listing whose `Changed` is open;
  `Changed` is closed after the server said that its list changed, and not after `Close`; a call returns the
  server's result for the tool and the arguments it was sent; a server that answers 401 is a failure that is
  `Refused`; a server that answers with an error of its own, and a server that cannot be reached, are each a
  failure that is not `Refused`; a sign-in over `sse` is a failure whose cause is `ErrNoSignIn`; a sign-in gives
  `fetch` a link with its state, keeps the grant by `Keep` and returns the tools; a `RefusalError` of `fetch` is
  the cause of the sign-in's failure; and the error of a `Keep` that fails, and of a `fetch` that fails otherwise,
  is in the error of the sign-in, which returns no failure

#### Scenario: Pipeline: A renewal the store fails is the call's error
- **GIVEN** a kept grant whose token has expired, and `Grants` whose `Renew` returns an error of its own
- **WHEN** the client of `internal/connectors/mcp` calls a tool
- **THEN** `errors.Is` finds that error in the error of the call, and the call returns no failure

#### Scenario: Pipeline: A sign-in names a response past the bound as every method does
- **GIVEN** the client of `internal/connectors/mcp` with a bound of 10 bytes, and a server that asks for no sign-in
- **WHEN** `SignIn` is called for it
- **THEN** no code is fetched, and the cause of the failure is the `TooLargeError` of 10

#### Scenario: Pipeline: An answer that is not one of MCP is the server's failure
- **GIVEN** a server that answers every request with the status 200 and a page of HTML
- **WHEN** the client of `internal/connectors/mcp` reads its tools
- **THEN** it returns a failure that is not `Refused` and no error

### Requirement: The port connectors.Registry

`connectors.Registry` SHALL be where a server is found by its name, by two methods. `Search` returns the active
servers whose name has the words, each with every remote and every package the registry gives; `Get` returns the
latest version of one server, or an error when the registry does not hold it or it is not active. Which remote or
package Duq connects SHALL be decided by the manager.

#### Scenario: Pipeline: The client of the registry keeps the active servers with their remotes
- **WHEN** the client of `internal/connectors/registry` searches a registry that answers an active entry with two
  remotes and a deleted one, and gets the deleted one
- **THEN** the search returns the active entry with both remotes and their headers, and the get returns an error

#### Scenario: Pipeline: The registry in memory and the client of the registry keep one contract
- **WHEN** the suite of the port `Registry` of `connectorstest` runs against the registry in memory and against the
  client of `internal/connectors/registry` over a registry of the test
- **THEN** every case passes for both: a search returns the entries whose name has the words, with their titles,
  descriptions, remotes and packages; a get returns the entry of a name; a get of a name the registry does not hold is an
  error; and a registry that fails is the error of both methods

#### Scenario: Pipeline: The client of the registry keeps the packages of an entry
- **WHEN** the client of `internal/connectors/registry` searches a registry that answers an active entry with no
  remote, an npm package with an argument and a variable, and an `oci` package
- **THEN** the search returns the entry with both packages, each with its type, identifier, version, transport,
  arguments and variables

### Requirement: What external-connectors stores

The capability SHALL store the connectors in `connectors` and the owner's decisions in `connector_tools`, which exist
because both survive a restart; `connectors.id` is the identity a decision and a secret are of. It SHALL keep one
secret per connector, `connector/<identity>`. Nothing a server says of its tools SHALL be stored: the list is held in
memory and read from the server again after a restart.

#### Scenario: Pipeline: The store of connectors keeps its contract on Postgres
- **GIVEN** the tables as the migrations leave them, the last of these tables being `0009_connectors_package.sql`
  ```sql
  CREATE TABLE connectors (
      name         text        PRIMARY KEY,
      id           text        NOT NULL UNIQUE DEFAULT gen_random_uuid()::text,
      title        text        NOT NULL,
      url          text        NOT NULL,
      transport    text        NOT NULL,
      headers      json        NOT NULL,
      connected_at timestamptz,
      sign_in      text        NOT NULL DEFAULT '',
      package      json
  );

  CREATE TABLE connector_tools (
      connector text NOT NULL REFERENCES connectors (id) ON DELETE CASCADE,
      name      text NOT NULL,
      state     text NOT NULL,
      PRIMARY KEY (connector, name)
  );
  ```
- **WHEN** the contract suite of the connectors' store runs against the adapter of Postgres
- **THEN** every case passes

#### Scenario: A connection survives a restart
- **GIVEN** `context7` connected on production with its tools set to `free`
- **WHEN** the stack is started again
- **THEN** `/connectors` lists `context7` with its tools `free`

#### Scenario: Pipeline: A package is kept with its connector
- **GIVEN** a connector of the transport `stdio` with the package npm `@example/notes` `1.2.0`, the argument `serve`
  and the variable `NOTES_KEY`, and one with an address
- **WHEN** both are added to the store, read again by name and listed
- **THEN** the first has the same package and variable and no address, and the second has no package

### Requirement: The configuration of external-connectors

The core SHALL read `DUQ_MCP_REGISTRY_URL`, a text, refused when it is not an absolute `http` or `https` address,
and `DUQ_CONNECTORS_SEARCH_LIMIT`, an integer, the servers one search of the registry asks for, refused when it is
not above zero. Neither has a default in code: the core SHALL NOT start without one of them or with a refused
value, and its error SHALL name the variable. A limit the registry refuses is told at a search, as any failure of
the registry is.

#### Scenario: Pipeline: A wrong variable of the catalogue stops the core
- **WHEN** the core is started without `DUQ_MCP_REGISTRY_URL`, with `DUQ_MCP_REGISTRY_URL` equal to `registry`,
  and with `DUQ_CONNECTORS_SEARCH_LIMIT` equal to `0`
- **THEN** each start fails, and its error names the variable

### Requirement: The libraries of external-connectors

The servers SHALL be spoken to by `github.com/modelcontextprotocol/go-sdk` (its sessions and its streamable HTTP,
SSE and IO transports), only in `internal/connectors/mcp`; the tables by `github.com/jackc/pgx/v5`, only in
`internal/connectors/postgres`; the arguments of a managing tool SHALL be checked by
`github.com/google/jsonschema-go` through `internal/toolschema`. The client of the registry is written by hand on
`net/http`: two `GET` requests of JSON.

#### Scenario: Pipeline: A call reaches a server through the SDK's session
- **WHEN** the client of `internal/connectors/mcp` calls a tool of a server of the streamable HTTP transport, and
  reads the tools of one of the SSE transport
- **THEN** the first server receives `tools/call` with the tool's name and arguments, and the second answers its
  tools

### Requirement: A failure of Duq's own store is the core's failure

A failure of the store of connectors or of the store of secrets — at an action, inside a call of a server, or while
a kept connector whose connection failed is removed — SHALL be returned as an error of the core. It SHALL NOT be told
as `did not connect`, `did not answer` or `did not sign in`, and SHALL NOT delete a connector, its tools or its
secrets.

#### Scenario: Pipeline: A store that fails while a call renews its token is the call's error
- **GIVEN** a connected connector with a kept sign-in, a server whose call renews the grant, and a store of secrets
  whose writes fail
- **WHEN** one of its tools is called
- **THEN** the call returns the store's error and no result, and the connector, its tools and the secret
  `oauth/<name>` are as they were

#### Scenario: Pipeline: A store that fails while the tools are read keeps the connector
- **GIVEN** a connector kept and not connected, with a kept sign-in, a server whose listing renews the grant, and a
  store of secrets whose writes fail
- **WHEN** it is connected again
- **THEN** the connection returns the store's error and no text, and the connector and the secret `oauth/<name>`
  are still kept

#### Scenario: Pipeline: A store that fails while a failed connection is undone is the request's error
- **GIVEN** a connector kept and not connected whose server answers 401 and cannot be signed in to, and a store of
  connectors whose removals fail
- **WHEN** it is connected again
- **THEN** the connection returns the store's error, and no text that begins with `<title> did not sign in: `

#### Scenario: The owner connects, uses and removes a server after the faults are closed
- **GIVEN** the production installation with the new version deployed
- **WHEN** the owner connects a server that asks for a sign-in and signs in, asks Duq something its tool answers and
  approves the card, sends `/connectors`, and removes the server
- **THEN** Duq tells the connection with its tools, the answer holds what the server returned, the list names the
  server, and after the removal `/connectors` no longer names it

### Requirement: The manager is built of its ports and the shipped list

`internal/connectors/manager` SHALL offer `New`, given its ports, the shipped servers, the sign-ins and its
configuration; `NewProvider`, the `tools.Provider` of the managing tools and of the tools the connected servers
list; `Commands`, the values of the port `command` for `connect`, `connectors` and `key`; and `Close`, which closes
every held list. The shipped servers SHALL be a Go literal of `cmd/duq`: no file is read for them and nothing
checks them at the start.

#### Scenario: Pipeline: The provider of the connectors keeps the contract of a tools provider
- **WHEN** the contract suite of `toolstest` runs against the provider over the ports in memory
- **THEN** every case passes

#### Scenario: Pipeline: Closing the manager closes every held list
- **GIVEN** two connected connectors whose lists are held
- **WHEN** the manager is closed
- **THEN** both listings are closed

#### Scenario: The shipped servers are offered after the list became code
- **GIVEN** the production installation with the new version deployed
- **WHEN** the owner sends `/connect`, then `/connect deepwiki`
- **THEN** the first answer has the line of every shipped server that is not connected, of `context7`, `deepwiki`,
  `microsoft-learn`, `huggingface`, `cloudflare-docs` and `gitmcp`, and the second says that DeepWiki is connected
  and names its tools

### Requirement: The model reads the content of a tool's result

The result of a server's tool SHALL be one text, a line for each content in the server's order: a text, and an
embedded resource with text, is its text; an image is `[image]`; audio is `[audio]`; a resource link is
`[resource_link] <uri> <name>`; an embedded resource with binary data is `[resource] <uri>`. A result with structured
content and no content SHALL be that content's JSON on one line. Any other content, and an embedded resource with no
resource, SHALL be the server's failure.

#### Scenario: Pipeline: Every kind of content is its line

- **GIVEN** a tool whose result holds, in this order, the text `first`, an image, audio, a resource link of the
  address `file:///a` and the name `a.txt`, an embedded resource of the address `file:///b` with the text `b`, an
  embedded resource of the address `file:///c` with binary data, and the text `second`
- **WHEN** it is called
- **THEN** the result is the seven lines `first`, `[image]`, `[audio]`, `[resource_link] file:///a a.txt`, `b`,
  `[resource] file:///c`, `second`

#### Scenario: Pipeline: Structured content alone is its JSON

- **GIVEN** a tool whose result holds no content and the structured content `{"t": "<a>", "n": 1.50}`
- **WHEN** it is called
- **THEN** the result is `{"n":1.50,"t":"<a>"}`: no white space between the tokens, the members ordered by name, the
  number as the server wrote it, and `<` and `>` as they are

#### Scenario: Pipeline: A result that holds nothing is the empty text

- **GIVEN** a tool whose result holds no content and no structured content
- **WHEN** it is called
- **THEN** the result is the empty text

#### Scenario: Pipeline: Structured content beside content is not read

- **GIVEN** a tool whose result holds the text `one` and the structured content `{"a": 1}`
- **WHEN** it is called
- **THEN** the result is `one`

#### Scenario: Pipeline: An embedded resource without a resource is the server's failure

- **GIVEN** a tool whose result holds an embedded resource that holds no resource
- **WHEN** it is called
- **THEN** the call returns a failure that is not `Refused` with the cause
  `a tool's result holds a resource without its contents`

### Requirement: A new connector is kept once there is something to keep
A connection of a server not kept SHALL write its connector only when it waits for a key, the link of its sign-in is
given, the server answered with its tools, or it failed and takes a value; any other that fails SHALL write and delete
nothing. A connector kept before SHALL be removed with its secrets only when its server takes no value, answered 401
and its sign-in ended before a link; otherwise it SHALL stay kept with its secrets and its sign-in under way.

#### Scenario: Pipeline: A new server that fails was never kept
- **GIVEN** a server that is not kept and whose tools cannot be read, a second one that answers 401 and cannot be
  signed in to, and stores that count their writes
- **WHEN** each is connected
- **THEN** the texts begin with `<title> did not connect: ` and `<title> did not sign in: `, and the store of
  connectors was asked to add and to remove nothing, and the store of secrets to delete nothing

#### Scenario: Pipeline: A new server is kept after it answered
- **GIVEN** a server that is not kept and lists the tool `find`
- **WHEN** it is connected
- **THEN** no connector is kept at the moment the server is asked for its tools, and afterwards the store holds the
  connector connected with `find`

#### Scenario: Pipeline: A kept connector whose server does not answer stays kept
- **GIVEN** a connector `srv` kept and not connected, with the secret `connector/srv`, whose server cannot be
  reached
- **WHEN** `srv` is connected again
- **THEN** the text begins with `<title> did not connect: `, and the connector `srv` and the secret `connector/srv`
  are still kept

#### Scenario: Pipeline: A server that fails without a value it takes is kept for it
- **GIVEN** servers that are not kept and declare the value `KEY`, not required: one whose tools cannot be read, and
  one that answers 401 and cannot be signed in to
- **WHEN** each is connected, and the owner then sends `/key <name> KEY k` while the server answers
- **THEN** each first text is that of the failure and then `It takes: KEY. The owner sends: /key <name> <value> <key>`,
  the connector is kept, and the second text says that the server is connected

### Requirement: Only a refusal signs a connector out or removes it

What a server did instead of what it was asked SHALL reach the manager as a value apart from an error, and an error
of the client of the servers SHALL be Duq's own failure, which removes nothing. Only a server that answered 401
SHALL be asked for a sign-in. One that could not be reached, or whose answer Duq cannot go on with, an answer that
is not one of MCP included, SHALL be told with its cause and SHALL remove nothing.

#### Scenario: Duq tells an address that is no MCP server and goes on
- **GIVEN** the production installation
- **WHEN** the owner sends `/connect https://example.com/`, and then any message
- **THEN** Duq answers `example.com did not connect: ` followed by the cause, `/connectors` does not name
  `example-com`, and the message is answered

#### Scenario: Pipeline: An error nobody saw a server make is the core's and removes nothing
- **GIVEN** a connector kept and not connected with the secret `connector/<name>`, and servers whose listing returns
  an error and no failure
- **WHEN** it is connected again
- **THEN** the connection returns that error and no text, and the connector and its secret are still kept

#### Scenario: Pipeline: A server that cannot be reached at a call begins no sign-in
- **GIVEN** a connected connector with a kept sign-in, whose server cannot be reached
- **WHEN** one of its tools is called
- **THEN** the result is an error that begins with `<title> did not answer: `, no sign-in is begun, and the
  connector, its tools and the secret `oauth/<name>` are as they were

### Requirement: A secret is kept only for a connector that is kept

A key or a grant SHALL be written only for a connector the store keeps at the write, in the one statement that
writes it: the store of secrets refuses the secret of a connector that is not kept with `secrets.ErrNoConnector`.
A write for a connector that is gone SHALL write nothing and be answered as an action whose connector is gone. No
secret SHALL be left for a connector that is not kept: the secrets of a connector are deleted with it.

#### Scenario: Pipeline: A key given while its connector is removed is no key of the next
- **GIVEN** a connector `srv` that waits for a key, and a store that removes it once it was read
- **WHEN** the owner sends `/key srv abc`, and a server that asks for the same header is then connected as `srv`
- **THEN** the first answer is `No MCP server is connected as srv.` without an error, no secret was written, and
  the second connector waits for its key

### Requirement: A name taken at another address is told by the write

A connection of a server that was not kept SHALL learn whether its name is kept from the store's write of its
connector, not from a read before it. When a connector at another address holds the name then, the connection SHALL
answer `<name> is connected at another address: <address>.` and keep nothing. When a connector at the same address
holds it, the connection SHALL go on with that connector.

#### Scenario: Pipeline: A connection that ends after another address took its name connects nothing
- **GIVEN** the servers `https://same.test/one` and `https://same.test/two`, neither kept, both named `same-test`
- **WHEN** the first is connected and, while its tools are read, the second is connected
- **THEN** the second answers that it is connected, the first answers
  `same-test is connected at another address: https://same.test/two.`, and the connector `same-test` is at
  `https://same.test/two` with the tools of the second server alone

#### Scenario: Pipeline: Two connections of one address both connect it
- **GIVEN** a server that is not kept and lists the tool `find`
- **WHEN** it is connected and, while its tools are read, connected again
- **THEN** both answers say that it is connected, and the store holds one connector, connected, with `find`

### Requirement: The same actions are commands of the core, kept as inputs

`/connect`, `/connectors` and `/key` of the owner SHALL be answered by the core itself with the text of the action,
without a card, and SHALL be appended to the journal as inputs of the kind `command`. `/connect` with one word that
holds a slash or names a shipped server connects it, and searches any other words; `/connectors` lists, removes or
sets states. An unknown form SHALL be answered with its usage, a stranger with the stranger's reply.

#### Scenario: The commands show and change the connections
- **GIVEN** the production installation with `context7` connected
- **WHEN** the owner sends `/connectors`, then `/connectors context7 off`, then `/connectors`
- **THEN** the first answer lists the tools of `context7` with their states, and the last lists them all as `off`

#### Scenario: Pipeline: The commands map to the actions
- **WHEN** the owner sends `/connect`, `/connect some words`, `/connect https://example.org/mcp`,
  `/connectors remove a`, `/connectors a free` and `/connectors a x free`
- **THEN** the search with an empty query, the search of `some words`, the connection of the address, the removal,
  the setting of every tool of `a` to `free` and the setting of `x` to `free` are called, and the owner is sent the
  text of each

#### Scenario: Pipeline: An unknown form gets the usage
- **WHEN** the owner sends `/connectors a b c d`, `/key` and `/key a`
- **THEN** the owner is sent the usage of `/connectors`, one line per form, none of which reads a server again,
  and twice the usage of `/key`, and the journal is given no word of the two calls of `/key`

#### Scenario: Pipeline: A stranger connects nothing
- **WHEN** a stranger sends `/connect https://example.org/mcp`
- **THEN** the stranger is sent the stranger's reply, and no action is called

#### Scenario: Pipeline: The connector commands are inputs of their kind
- **WHEN** the owner sends `/connect`, `/connectors` and `/key a b`
- **THEN** the journal holds three `input.received` of the kind `command` and none of the kind `message` of them,
  and no event holds `b`

### Requirement: The model is given a server's tools as the server lists them

Every engine SHALL reach through `tool_call`, behind the approval gate, every tool the connected servers list that
is not `off`, named `<connector>_<tool>`, with the description and the schema the server lists. A tool in the state
`asks` SHALL run only after the owner's confirmation; a `free` one SHALL run at once. A call SHALL reach the server
under the tool's own name, with the values the owner gave and every required header declared with a constant
value.

#### Scenario: A free tool answers a question
- **GIVEN** `context7` connected on production and its tools `free`
- **WHEN** the owner asks Duq for the documentation of a library
- **THEN** the model's reply in the journal holds a call of `tool_call` that names a tool `context7_…` and its
  result, and the owner is shown no card

#### Scenario: A tool that asks waits for the owner
- **GIVEN** a tool of `context7` in the state `asks`
- **WHEN** the model calls it
- **THEN** the owner receives the approval card of that call, and the tool runs only after `Approve`

#### Scenario: Pipeline: The list holds what the server lists, without the tools that are off
- **GIVEN** the connectors `b`, whose server lists `x` and `y`, `x` set to `free` and `y` to `off`, and `a`, whose
  server lists `z.1`, with no decision
- **WHEN** the provider of the connectors lists its tools
- **THEN** after the five managing tools the list is `a_z_1` with consequences and `b_x` without, in that order,
  with the descriptions the servers list, each deferred, of the groups `a` and `b`

#### Scenario: Pipeline: An approved call finds its tool after a restart
- **GIVEN** a connected connector `a` whose server lists `x`, an approval of `a_x` that waits in the journal, and a
  manager built anew over the same store
- **WHEN** the approved call is run
- **THEN** the server of `a` is asked for its list and then called with the tool `x` and the frozen arguments

#### Scenario: Pipeline: A call goes to the server under the tool's own name
- **GIVEN** the connector `a` whose server lists the tool `z.1`, and the kept value `k` of its header `X-Key`
- **WHEN** `a_z_1` is called with the arguments `{"q":1}`
- **THEN** the server of `a` is called with the tool `z.1`, those arguments and the header `X-Key: k`

#### Scenario: Pipeline: A constant required header is sent as declared
- **GIVEN** a server whose required header `X-Version` declares the value `2` and that declares no other header
- **WHEN** it is connected, and one of its tools is called
- **THEN** the owner is asked for no key, and the server receives `X-Version: 2` when its tools are read and when
  the tool is called

### Requirement: Duq lists and removes what is connected

The model SHALL be given tools that list the connected servers with their tools and states, and remove a server.
There SHALL be no tool and no command that reads a server's tools again: the list follows the server by the rule
of `The model is given a server's tools as the server lists them`. Removing SHALL be a tool with consequences and
SHALL delete the server, the owner's decisions about its tools and its secret, and close the held list.

#### Scenario: Duq removes a server on the owner's word
- **GIVEN** `context7` connected on production
- **WHEN** the owner tells Duq to disconnect Context7 and approves the card of `connectors_remove`
- **THEN** Duq answers that it is removed, and `/connectors` answers `No MCP server is connected.`

#### Scenario: Pipeline: Removing deletes the server, its decisions and its secret
- **GIVEN** a connector `a` with a decision, a held list and the secret `connector/<identity>`
- **WHEN** `connectors_remove` is called for `a`
- **THEN** the store holds no connector `a`, the secret is gone, the held list is closed, and the text is
  `<title> is removed.`

### Requirement: A failure of the core is an error and a failure of a server is text

The manager SHALL return a failure of the core as an error and tell only a failure of the server as text. An
answered call SHALL be its result whatever the close of its session returns. A removal SHALL end the wait of the
connector's sign-in, then delete the connector with the decisions about its tools and with its secrets as one
change of the database: all of it is gone, or none of it. A sign-in its removal ended SHALL tell nothing. A cut
result SHALL be valid UTF-8.

#### Scenario: Pipeline: A listing fails as the core when the core fails

- **WHEN** the store of secrets fails while the tools of a connected connector are listed for the model
- **THEN** the listing returns the error, and no tool

#### Scenario: Pipeline: A name is not free when the store fails

- **WHEN** the store of connectors fails while a name is checked
- **THEN** the connection returns the error

#### Scenario: Pipeline: A removal that fails removes nothing
- **GIVEN** a connector `srv` with its two secrets, and a store of connectors whose removal fails
- **WHEN** `srv` is removed
- **THEN** the removal returns the store's error, and `srv` is still kept with both secrets

#### Scenario: Pipeline: A removed connector ends its sign-in silently

- **WHEN** a connector with a sign-in under way is removed
- **THEN** the owner is told only that it is removed, and the connector is dropped once

#### Scenario: Pipeline: A result is cut between characters

- **WHEN** the bound of a result falls inside a character of several bytes
- **THEN** the kept text ends before that character

#### Scenario: The owner removes a server and connects it again after its secrets go with it
- **GIVEN** the production installation with the new version deployed, and a server connected before it that asked
  for a key
- **WHEN** the owner asks Duq something that server's tool answers, removes the server, and connects it again
- **THEN** the tool answers with the key kept before the deployment, Duq tells the removal, the table `secrets`
  holds no row of the removed connector, and the second connection asks for the key again

### Requirement: Duq connects a server by its name or its address

`connectors_connect` SHALL run after the owner's `Approve`. It SHALL take, in this order, a kept connector's name,
a name or an address of the shipped list, another `https://` address, or a name of the registry; read the server's
tools over MCP; and keep the server, connected, and nothing of its tools. Connecting a connected server SHALL read
its list as every reader does and answer `<title> is already connected.`, or `<title> did not answer: <cause>`.

#### Scenario: Duq connects a server from the catalogue on the owner's word
- **GIVEN** the production installation without `context7`
- **WHEN** the owner writes to Duq in Telegram, in their own words, to connect Context7
- **THEN** the owner receives the approval card of `connectors_connect` with the server `context7`
- **AND** after `Approve` Duq answers that Context7 is connected and names its tools

#### Scenario: Duq connects a server by its address
- **WHEN** the owner asks Duq to connect `https://mcp.deepwiki.com/mcp` and approves the card
- **THEN** Duq answers that the server is connected, and `/connectors` names `deepwiki`

#### Scenario: Pipeline: A shipped server's address connects the shipped server
- **GIVEN** the shipped server `deepwiki` at `https://mcp.deepwiki.com/mcp`
- **WHEN** `connectors_connect` is called with `https://mcp.deepwiki.com/mcp`
- **THEN** the store holds the connector `deepwiki` with the title `DeepWiki`, and the registry is asked nothing

#### Scenario: Pipeline: Connecting keeps the server and nothing of its tools
- **GIVEN** a server with the tools `a.b`, `a_b` and one, `<long>`, whose model name is longer than 64 characters
- **WHEN** it is connected
- **THEN** the store holds the connector, connected, with no decision
- **AND** the text is `<title> is connected as <name> with 1 tool: a.b.`, the line `Not offered: a_b (its name for
  the model is the one of an earlier tool), <long> (its name for the model is longer than 64 characters).` and the
  line `Every tool asks the owner before it runs.`, and the provider lists of it `<name>_a_b` alone, with
  consequences

#### Scenario: Pipeline: A connected server is not connected again
- **GIVEN** a connector `context7`, connected, whose list is held
- **WHEN** `connectors_connect` is called with `context7`
- **THEN** its text is `Context7 is already connected.`, and the server is asked nothing

#### Scenario: Pipeline: Connecting a connected server that fails says so
- **GIVEN** a connector `a` titled `A`, connected, whose list is not held and whose server fails with `boom`
- **WHEN** `a` is connected
- **THEN** the text begins with `A did not answer: `

### Requirement: An action on a server that is not kept or does not answer is told

Setting the tools and a removal of a name that is not kept SHALL answer `No MCP server is connected as <name>.`.
Setting the tools of a server that fails its listing SHALL answer `<title> did not answer: <cause>` and keep no
state, and so SHALL its card refuse. A call of a server's tool that fails SHALL be the error result
`<title> did not answer: <cause>`, and a name that is no tool the error result `unknown tool "<name>"`.

#### Scenario: Pipeline: Setting the tools of an unknown connector or of a failing server is told
- **GIVEN** a connected connector `a` titled `A` whose server fails with `boom`
- **WHEN** `connectors_set_tools` is called for `b`, then for `a`, each with the state `free`
- **THEN** the texts are `No MCP server is connected as b.` and one that begins with `A did not answer: `, and no
  state is kept

#### Scenario: Pipeline: A call of a server that fails is an error result
- **GIVEN** a connector titled `A` whose server lists a tool and then fails a call with `boom`
- **WHEN** its tool is called, and a tool `a_none` it does not have
- **THEN** the results are errors: one that begins with `A did not answer: `, and `unknown tool "a_none"`

### Requirement: external-connectors is built of its packages

The capability SHALL be built of `internal/connectors` (the ports and their values), with below it `manager` (the
actions, the catalogue, the vault, the held lists, the provider of the tools, the commands), `postgres` (the
store), `mcp` (the client of the servers), `registry` (the registry's client) and `connectorstest` (the contracts
and the ports in memory). A rule of the capability SHALL be written in the manager alone, and the manager SHALL ask
the registry through its catalogue alone.

#### Scenario: Pipeline: A tool without a decision asks by the manager's rule
- **GIVEN** the store in memory, and a connected connector whose server lists `a`, set to `free`, and `b`
- **WHEN** the provider lists its tools
- **THEN** `a` is without consequences and `b` with, and the store holds the one decision, of `a`

### Requirement: The list of a server's tools is held in memory
Duq SHALL read a server's tools whole in its session when used, and hold them in memory while list changes can be
heard (`Changed() != nil`) until `notifications/tools/list_changed`, session end, removal, or stop. When `Changed()`
is `nil`, each read SHALL ask the server again, while the last read list stays in memory for name lookups. `connectors_list`
SHALL read connected servers side-by-side.

#### Scenario: A server's tools are read again after a restart
- **GIVEN** `context7` connected on production, one of its tools set to `free`
- **WHEN** the stack is started again, and the owner asks Duq for the documentation of a library
- **THEN** the model's reply in the journal holds a call of `tool_call` that names a tool `context7_…` and its
  result, and `/connectors` lists the tools of `context7`, that one `free`

#### Scenario: Pipeline: A held list is not read again
- **GIVEN** a connected connector whose server lists `x` and whose changes are heard
- **WHEN** its group is read twice and `x` is called
- **THEN** the server was asked for its list once

#### Scenario: Pipeline: A server that says its list changed is read again
- **GIVEN** a connected connector whose server lists `x` and whose changes are heard
- **WHEN** the server lists `x` and `y`, says its list changed, and its group is read again
- **THEN** the list holds `x` and `y`, and the server was asked for its list twice, in the one session

#### Scenario: Pipeline: A server whose changes cannot be heard is read each time
- **GIVEN** a connected connector whose session returns `nil` from `Changed()`
- **WHEN** its group is read twice after the server adds a tool `y`
- **THEN** the server was asked for its list twice, and the second read holds `y`

#### Scenario: Pipeline: A server that does not answer its listing has no tools until it answers
- **GIVEN** the connected connectors `a`, whose server fails with `boom`, and `b`, whose server lists `x`
- **WHEN** `a` and `b` are read, `a` then lists `y`, and `a` is read again
- **THEN** the first read of `a` returns a refusal and `b` returns `b_x`, and the second read of `a` returns `a_y`

#### Scenario: Pipeline: A connector that is not connected is not listed for the model
- **GIVEN** a kept connector that waits for a key, whose server lists `x` to anybody
- **WHEN** the groups are listed
- **THEN** no group is returned for it, and its server is asked nothing

### Requirement: A decision is of the tool's name alone

A decision of the owner SHALL be kept by the tool's name alone. Duq SHALL NOT compare a tool's description or
schema with an earlier one, SHALL keep no copy, hash or fingerprint of either, and SHALL tell nothing as new,
changed or gone; no tool returns to `asks` by itself. A decision about a tool the server lists no more SHALL stay
with its connector and apply when the server lists that name again.

#### Scenario: Pipeline: A decision is by the tool's name whatever the server says of the tool
- **GIVEN** a connector whose server lists `a` and `b`, `a` set to `free`
- **WHEN** the server says that its list changed, and then lists `a` with another description and schema, and a
  new `c`, and no `b`
- **THEN** the provider lists `a` without consequences, with the new description, and `c` with consequences
- **AND** when the server lists `b` again after `b` was set to `off` before it went, `b` is not listed

### Requirement: The connections made before are not kept

The connections of an installation made before this change SHALL NOT be kept: one migration drops `connectors`
and `connector_tools`, creates them anew and deletes the secrets `connector/*` and `oauth/*`, and touches no other
table and no other secret. The core SHALL start whatever the journal holds of them: an approval that waits for a
tool of a dropped connector is answered `unknown tool "<name>"` when the owner approves it.

#### Scenario: Pipeline: The migration keeps no connection and no secret of one
- **GIVEN** a database as it was before the migration 7, with a connector `srv`, a tool of it, the secrets
  `connector/<identity>` and `oauth/<identity>`, a secret of a channel and a user
- **WHEN** the migrations are applied
- **THEN** `connectors` and `connector_tools` are empty and of the new form, neither secret of the connector is
  kept, and the secret of the channel and the user are as they were

#### Scenario: The owner connects the servers again after the new version
- **GIVEN** the production installation with two servers connected before the new version
- **WHEN** the new version is deployed, and the owner sends `/connectors`, then connects one of the servers again
- **THEN** the first answer is `No MCP server is connected.`, the core started without an error, and the
  connection names the server's tools

### Requirement: The port connectors.Decisions

`connectors.Decisions` SHALL keep what was decided of a kept connector, as a port of its own beside
`connectors.Store`, which has the five methods a port may have (`A-4`); one adapter is both. `SetConnected` marks
the connector given connected and empties its link; `SetState` keeps the state for every name given, written or
replaced. Both are of the identity given, and `ErrNotFound` for one that is not kept.

#### Scenario: Pipeline: A decision is of the connector it was made for
- **GIVEN** the connectors `a` and `b` in a store of the contract suite, and the tools `x` and `y` of `b` set to
  `free`
- **WHEN** the tools `y` and `z` of `b` are set to `off`
- **THEN** `List` gives `b` the decisions `x` `free`, `y` `off` and `z` `off`, and `a` none

### Requirement: The catalogue is the hub's at that moment

The catalogue SHALL be read from the project's hub at every search and connection, and nothing of it SHALL be kept. A
hub that fails SHALL be the line `The catalogue did not answer: <cause>` of a search, and a server named by its name
SHALL then not be connected: `<name> did not connect: the catalogue did not answer: <cause>`. A server given by its
address SHALL be connected without the hub.

#### Scenario: Pipeline: The catalogue is of the hub at that moment
- **GIVEN** a server the hub's catalogue has
- **WHEN** it is searched for, is removed from the hub and is searched for again
- **THEN** the first search has it and the second does not
- **AND** when the hub then fails, a search has the line `The catalogue did not answer: <cause>`, the connection by the
  name is refused with that cause, and a connection link still connects its server

### Requirement: A server the project did not check is marked

A server SHALL be checked when it is one of the shipped list, by its name there, and a package in the version of the
list, and only then. The line of a server that is not checked SHALL end, in a search, with ` (not checked by Duq)`,
after ` (needs a key)` when it has it. The card of `connectors_connect` SHALL end with the line `not checked by Duq`
when the server it shows is not checked, whatever the call named. Nothing of the mark SHALL be kept.

#### Scenario: The owner sees in a search which servers are not checked
- **GIVEN** the production installation
- **WHEN** the owner sends `/connect notion`
- **THEN** every line of a server of the registry ends with `(not checked by Duq)`, and no line of a shipped server
  does

#### Scenario: The owner sees on the card that a server is not checked
- **GIVEN** the production installation
- **WHEN** the owner asks Duq to connect a server by an address that is not of the shipped list, and then a shipped
  server
- **THEN** the first card ends with the line `not checked by Duq`, and the second has no such line

#### Scenario: Pipeline: The card of a shipped server carries no mark
- **GIVEN** the shipped server `deepwiki`, titled `DeepWiki`, at `https://deepwiki.test/mcp`
- **WHEN** the model calls `connectors_connect` with `deepwiki`, and with `https://deepwiki.test/mcp`
- **THEN** each card is the one line `Connect DeepWiki — https://deepwiki.test/mcp (streamable-http)`

#### Scenario: Pipeline: The card of a kept server that is not shipped carries the mark
- **GIVEN** a kept connector `srv` at `https://srv.test/mcp`, which the shipped list does not have
- **WHEN** the model calls `connectors_connect` with `srv`
- **THEN** the card is `Connect Title of srv — https://srv.test/mcp (streamable-http)` and `not checked by Duq`

#### Scenario: Pipeline: A checked package carries no mark, and another version of it does
- **GIVEN** the shipped list with the package `@example/notes` `1.2.0` of npm, and a registry with that package and with
  the package `@example/other`
- **WHEN** the model searches, and calls `connectors_connect` with the shipped package, and with the registry's one
  after it became `1.3.0`
- **THEN** the line of the shipped package and its card have no mark, and the lines of the registry's packages and the
  card of `1.3.0` end with `not checked by Duq`

#### Scenario: The owner is offered a checked package
- **GIVEN** the production installation, and a package approved in the hub's catalog
- **WHEN** the owner sends `/connect`
- **THEN** the package has a line with its version and without `not checked by Duq`

### Requirement: A tool Duq cannot offer is named with why
Duq SHALL NOT offer a tool whose model name is longer than 64 characters or equals an earlier one's, whose name holds
a NUL character, or whose input schema does not pass `toolschema.Read` (a resolving JSON object). One function SHALL
choose, wherever the list is read. The text of a connection and `connectors_list` SHALL name every such tool with why.

#### Scenario: The owner is told which tools of a server Duq does not offer
- **GIVEN** the production installation and a server one of whose tools has a name for the model longer than 64
  characters
- **WHEN** the owner connects it, and sends `/connectors`
- **THEN** the answer of the connection has the line `Not offered: ` with the tool's name and
  `(its name for the model is longer than 64 characters)`, and the list has under the connector the line
  `  <tool>: not offered, its name for the model is longer than 64 characters`

#### Scenario: Pipeline: The tools Duq offers of a list are chosen once
- **GIVEN** a server that lists `a.b`, `a_b`, a tool `nul` followed by a NUL character, a tool `broken` whose input
  schema is `{"type":"object","properties":[]}`, and a tool `bool` whose input schema is `true`
- **WHEN** it is connected and `connectors_list` is called
- **THEN** only `a.b` is offered, and both `broken` and `bool` are left out with
  `its input schema is not one Duq reads`

### Requirement: A connected server is spoken to in one kept session
Duq SHALL open one MCP session per connected server at first use and keep it in memory until it ends (404, 401, or
SDK end), the connector is removed, or the core stops. `Session.Changed()` SHALL return `nil` when the server does
not declare `tools.listChanged` or speaks streamable HTTP older than `2026-07-28`.

#### Scenario: A server keeps what a call told it for the next call
- **GIVEN** a server connected on production that gives its sessions an identifier and keeps for a session what a
  call told it
- **WHEN** the owner asks Duq for something that calls a tool of it, and then for something whose call needs what
  the first left
- **THEN** the second call's result in the journal holds what the first call left

#### Scenario: Pipeline: A server keeps between two calls of a session what the first told it
- **GIVEN** a server of the streamable HTTP transport that counts the calls of a session, and a session the client
  of `internal/connectors/mcp` opened with it
- **WHEN** the tools are read and the tool is called twice in the session
- **THEN** the calls answer `1` and `2`, and every request after the opening carries the one identifier the server
  gave

#### Scenario: Pipeline: Every request to a server is of its one session
- **GIVEN** a connected connector whose server lists `x`
- **WHEN** its tools are read, `x` is called twice, and `connectors_list` is called
- **THEN** the server was opened one session, which is open

#### Scenario: Pipeline: A session the server ended is ended and its request is the server's failure
- **GIVEN** a session with a server that then answers every request with its identifier with 404, without a body
  and with a JSON-RPC error
- **WHEN** a tool is called in the session
- **THEN** the call is a failure that is no refusal, the session is ended, its close sends the server nothing, and
  a session opened then answers the call

#### Scenario: Pipeline: A session the server ended is opened anew at the next use
- **GIVEN** a connected connector whose tools were read, and whose server then ended the session
- **WHEN** a tool of it is called twice and its tools are read
- **THEN** both calls return the server's result, two sessions were opened of which the second is open, and the
  list was read in each

#### Scenario: Pipeline: A session the server refused Duq in is ended
- **GIVEN** a session with a server that then answers 401
- **WHEN** a tool is called in the session
- **THEN** the call is a refusal, and the session is ended

#### Scenario: Pipeline: A session renews its sign-in after the request that opened it ended
- **GIVEN** a session opened with a kept sign-in whose token is valid for a minute
- **WHEN** a tool is called in it an hour later, with a token endpoint that answers and with one that cannot be
  reached
- **THEN** the first call returns the server's result with the token renewed once, and the second is a failure that
  is no refusal

#### Scenario: Pipeline: The client hears a server say that its list changed
- **GIVEN** a server of the test that speaks the revision 2026-07-28 and declares `tools.listChanged`, and its
  tools read in a session of the client of `internal/connectors/mcp`
- **WHEN** a tool is added to the server
- **THEN** the session's `Changed` taken before the reading is closed, the list read again in the session holds
  both tools and stands, and after `Close` the server holds no stream of the client

#### Scenario: Pipeline: A server that cannot say its list changed is not listened to
- **GIVEN** a server of the revision 2026-07-28 that does not declare `tools.listChanged`, and a streamable HTTP
  server of an older revision
- **WHEN** the client of `internal/connectors/mcp` opens a session with each
- **THEN** `Changed()` is `nil` for both, the session is not ended, and after `Close` the server holds no stream
  of the client

### Requirement: Every write names the connector it was read as

The store SHALL give a connector an identity when it keeps it, and give it to no other, one kept later under its name
included. Every write that follows a read of a connector — its tools, their states, its keys, its grant, the link of
its sign-in — SHALL be made for that identity and change nothing of a connector kept under its name since. An action
whose connector is gone SHALL answer `No MCP server is connected as <name>.`; it is no error of the core.

#### Scenario: Pipeline: A key given while its connector is replaced reaches no server of the other
- **GIVEN** a connector `srv` at `https://one.test/mcp` that waits for a key, and a store that, once `srv` was
  read, removes it and keeps a connector `srv` at `https://two.test/mcp` that asks for the same header
- **WHEN** the owner sends `/key srv abc`
- **THEN** the answer is `No MCP server is connected as srv.` without an error, the kept `srv` waits for a key,
  and the server at `https://two.test/mcp` is asked nothing

#### Scenario: Pipeline: A call whose connector was replaced carries no key of the other
- **GIVEN** a connected connector `srv` at `https://one.test/mcp` with the tool `find`, and a store that, once the
  connectors were listed, removes it and keeps a connector `srv` at `https://two.test/mcp` with a key of its own
- **WHEN** `srv_find` is called
- **THEN** the server at `https://two.test/mcp` is asked nothing, and no request carries its key

#### Scenario: A server is connected, used and removed after the connectors were identified
- **GIVEN** the production installation with the new version deployed
- **WHEN** the owner connects a server that asks for a key and sends the key, asks Duq something its tool answers
  and approves the card, removes the server, and connects it again
- **THEN** Duq tells the connection with its tools, the answer holds what the server returned, Duq tells the
  removal, and the second connection asks for the key again

### Requirement: Removing a connector while it is used is no error of the core

When a connector is removed while an action on it is under way, the action SHALL answer `No MCP server is connected as
<name>.` and write nothing. The list of the connectors and the tools given to the model SHALL each be made of one read
of the connectors with their tools. A removal of a connector removed meanwhile SHALL answer as a removal. A call of a
tool whose sign-in is removed while the call renews it SHALL be the call's failure. None of these SHALL be an error of
the core.

#### Scenario: Pipeline: A connector removed during its connection is told as not connected
- **GIVEN** a connector `srv` kept and not connected, whose server has not yet answered the connection
- **WHEN** `srv` is removed, and the server then answers
- **THEN** the connection answers `No MCP server is connected as srv.` without an error, and `srv` is not kept

#### Scenario: Pipeline: The connectors and their tools are listed by one read
- **GIVEN** the connected connectors `one` and `two`, and a store that counts what it is asked and removes `one`
  once the connectors were listed
- **WHEN** `/connectors` is answered, and when the tools are given to the model
- **THEN** there is no error, each asked the store for the list once and for the tools of no connector, and each
  names the tools of both, as they were read

#### Scenario: Pipeline: A connector removed before its tools are set is told as not connected
- **GIVEN** a connected connector `srv`, and a store that removes it once it was read
- **WHEN** its tools are set to `free`, or the card of `connectors_set_tools` is made for it
- **THEN** the answer is `No MCP server is connected as srv.` without an error

#### Scenario: Pipeline: A connector removed twice at once is removed
- **GIVEN** a connected connector `srv` titled `Srv`, and a store that removes it once it was read
- **WHEN** `srv` is removed
- **THEN** the answer is `Srv is removed.` without an error

#### Scenario: Pipeline: A sign-in removed before a call renews it is the call's failure
- **GIVEN** a connected connector `srv` with a kept sign-in, and a server whose call renews the grant after the
  sign-in was removed
- **WHEN** its tool is called
- **THEN** the call returns an error result that begins with `<title> did not answer: `, and no error

### Requirement: The owner gives a server any value it declares by its name

`/key <name> <value> <key>`, where `<value>` is exactly the name of a header or a variable the server declares and a
key follows, SHALL keep the key for it in place of an earlier one, and give the journal the name, the connector's
identity and `<value>`. It SHALL end the sign-in under way, close the held session, go on with the connection, and
answer with a text that begins with `<title> is given <value>.`.

#### Scenario: A server is given a key it does not require
- **GIVEN** a server connected on production whose package declares a key it does not require
- **WHEN** the owner sends `/key <name> <value> <key>`
- **THEN** Duq answers that the server is given the value, `/connectors` marks it `(given)`, and the journal holds no
  event with the key

#### Scenario: Pipeline: A value given by its name reaches the server at once
- **GIVEN** the connected server `srv` that declares the header `X-Key` with `Bearer {key}`, not required, with a held
  session
- **WHEN** the owner sends `/key srv X-Key a b`
- **THEN** the held session is closed, the next one carries `X-Key` equal to `Bearer a b`, the text begins with
  `Srv is given X-Key.`, and the words the journal is given are `srv`, the identity of the connector and `X-Key`

#### Scenario: Pipeline: A value given while a sign-in is under way ends the sign-in
- **GIVEN** the connector `srv` that waits for a sign-in and takes `X-Key`
- **WHEN** the owner sends `/key srv X-Key k` and the server lists its tools for it
- **THEN** the text says that `srv` is connected, no link is kept, and no notice of the sign-in is given

### Requirement: The owner is told the values a server takes

A server takes every value it declares that is not asked of the owner. The text of a connection, and the answer to a
`/key` nothing waited for, SHALL end, when the server takes values the owner has not given, with the line
`It takes: <name>, <name>. The owner sends: /key <name> <value> <key>`.

#### Scenario: Pipeline: The text of a connection names the values a server takes
- **GIVEN** a server that declares `A` and `B`, not required, and lists the tool `find`
- **WHEN** it is connected
- **THEN** the last line of the text is `It takes: A, B. The owner sends: /key <name> <value> <key>`

#### Scenario: Pipeline: A key for no name of a value is told what the server takes
- **GIVEN** the connected server `srv` that takes `X-Key`
- **WHEN** the owner sends `/key srv abc`
- **THEN** no secret holds `abc`, and the answer is `Nothing asks for a key.` and the line of the values it takes

### Requirement: The list names the values a server takes

`connectors_list` SHALL give a connector whose server takes values, between its line and its tools, the line
`  takes by /key: <name>, <name>`, each value the owner gave marked ` (given)`.

#### Scenario: Pipeline: The list names the values a server takes
- **GIVEN** the connected connector `notes` whose server declares `A` and `B`, not required, `B` given by the owner,
  and lists the tool `find`
- **WHEN** `connectors_list` is called
- **THEN** its lines are that of the connector, `  takes by /key: A, B (given)` and `  find: asks`

### Requirement: A server of the catalogue without an address is connected by the owner's link

A server of the catalogue with neither an address nor a package SHALL be kept and wait for the connection link of the
owner's own server, which the owner is asked for by `<title> needs its connection link: <the header's description>`.
The link SHALL give the connector its address and the token of its header; anything else SHALL be refused.

#### Scenario: The owner connects a server of the catalogue by a link
- **GIVEN** a server without an address in the catalogue of the project's hub
- **WHEN** the owner asks Duq to connect it, approves the card and gives the link Duq asks for
- **THEN** the server is connected under the catalogue's name and title

#### Scenario: Pipeline: A server without an address waits for its link and is connected by it
- **GIVEN** the server `own` of the catalogue without an address, whose required header `Authorization` is of the value
  `Bearer {token}`
- **WHEN** it is connected, and `https://srv.test/mcp#token=t1` is given in the client or by `/key`
- **THEN** the first answer is `Own needs its connection link: <description>. The owner sends it to Duq.`, and
  after the second `own` is connected at `https://srv.test/mcp`, which was sent `Authorization: Bearer t1`

#### Scenario: Pipeline: What is not a connection link leaves the server waiting
- **GIVEN** `own`, which waits for its link
- **WHEN** it is given `abc`, or a link of an address Duq does not connect to
- **THEN** the client is refused with why, and `own` still waits for its link

### Requirement: A link is given to the server that waits for one

A link of an address no connector is kept at, in a message or a call of `/connect`, SHALL be given to the connector
that waits for its link when exactly one does.

#### Scenario: Pipeline: A link in a message is given to the server that waits for one
- **GIVEN** `own`, which waits for its link
- **WHEN** a message with `https://srv.test/mcp#token=t1` is received
- **THEN** the card of `connectors_connect` for `https://srv.test/mcp` is `Connect Own — https://srv.test/mcp
  (streamable-http)`, without `not checked by Duq` and without `Asks for`

### Requirement: A connection link connects a server that lets in by a token

`https://<address>#token=<token>`, given to `/connect` or pasted in the client, SHALL connect the server at the address
with `Authorization: Bearer <token>`. The token SHALL be kept as the key of the connector kept at that address, in
place of an earlier one, and SHALL NOT reach the journal, the model or the registry. Given as the key its server waits
for, the link SHALL give its token.

#### Scenario: Pipeline: A connection link connects its server at once
- **WHEN** `connect` is called with `https://srv.test/mcp#token=t1`
- **THEN** the journal is given `https://srv.test/mcp`, the reply is the text of the connection, and the server was sent
  `Authorization: Bearer t1`

#### Scenario: Pipeline: A connection link renews the token of a connected server
- **GIVEN** a server connected by a link
- **WHEN** it is connected by a link with the token `t2`
- **THEN** the text is `<title> is already connected.`, and the server was asked for its tools with `t2`

#### Scenario: Pipeline: A connection link of a server that refuses its token keeps nothing
- **WHEN** a server is connected by a link whose token it refuses, and it cannot be signed in to
- **THEN** the text begins with `<title> did not sign in: `, and neither the connector nor the token is kept

#### Scenario: Pipeline: A connection link given as the key gives its token
- **GIVEN** a connector at `https://srv.test/mcp` that waits for a key
- **WHEN** it is given `https://srv.test/mcp#token=t1` in the client or by `/key`
- **THEN** the server was sent `Authorization: Bearer t1`, and a link of another address is kept as any other key

### Requirement: A message with a connection link stays a message

The token of every connection link in a message of the owner SHALL be kept, and the journal and the model SHALL be
given the text with `<address> (connection link, its token is hidden)` in the place of each link.

#### Scenario: The owner connects a server by one link
- **WHEN** the owner sends Duq a message with the connection link of a server and approves the card
- **THEN** the model answers the message in its own words, the server is connected, and the journal holds no event
  with the token

#### Scenario: Pipeline: A connection link in a message is hidden and the message stays
- **GIVEN** a server at `https://srv.test/mcp` that lets in by the token `t1`
- **WHEN** the message `connect (https://srv.test/mcp#token=t1), please` is received, and `connectors_connect` is then
  approved for `https://srv.test/mcp`
- **THEN** the message reads `connect (https://srv.test/mcp (connection link, its token is hidden)), please`, nothing
  was asked of the server before the approval, and it was then sent `Authorization: Bearer t1`

#### Scenario: Pipeline: A message without a connection link is left as it is
- **WHEN** a message holds an address without a token, or a link of `http`
- **THEN** its text is not changed and no connector is kept

#### Scenario: Pipeline: The journal is given the text a command redacted
- **WHEN** a message that calls no command carries a secret of a command
- **THEN** the journal holds one message, of the text the command returned, and no event with the secret
