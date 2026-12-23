## MODIFIED Requirements

### Requirement: The model searches the catalogue

The model SHALL be given `connectors_search`. Its text SHALL hold a line `<name> — <title>: <description>` for every
shipped server that is not kept, then, for a query that is not empty, one for every active server of the MCP
Registry at `DUQ_MCP_REGISTRY_URL` with a `streamable-http` or `sse` remote or a package Duq runs, ending with
` (needs a key)` when a header or a variable is asked of the owner. A registry that fails SHALL be the line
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

### Requirement: A connection that fails is told with its cause

A connection that fails SHALL keep no new connector and answer `<server> did not connect: <cause>` for a name the
registry does not hold, a server Duq can neither reach nor run, or one with no name, `<title> did not connect:
<cause>` for a server whose tools cannot be read, and `<title> asks for a sign-in over a transport Duq
cannot sign in over.` for a 401 over `sse`. A name kept at another address after the card SHALL be refused with
`<name> is connected at another address: <address>.`.

#### Scenario: Pipeline: A server that fails is told with its cause
- **GIVEN** a server whose tools cannot be read, with the error `boom`
- **WHEN** it is connected
- **THEN** the text is `<title> did not connect: calling "tools/list": boom`, and no connector is kept

#### Scenario: Pipeline: A server that asks for a sign-in over SSE is refused
- **GIVEN** a server of the transport `sse` that answers 401 and declares no key
- **WHEN** it is connected
- **THEN** the text is `<title> asks for a sign-in over a transport Duq cannot sign in over.`, and no connector is
  kept

#### Scenario: Pipeline: A server the registry does not know or Duq cannot reach is told
- **GIVEN** a registry that does not hold `io.example/none` and holds `io.example/local` whose only package is of
  the type `oci`
- **WHEN** each is connected
- **THEN** the texts begin with `io.example/none did not connect: ` and are
  `io.example/local did not connect: io.example/local has neither a remote address Duq connects to nor a package Duq runs`,
  and nothing is kept

#### Scenario: Pipeline: A name kept elsewhere after the card is told with its address
- **GIVEN** the card of `connectors_connect` for `https://srv.test/mcp`, and a connector `srv-test` kept at
  `https://srv-test.test/mcp` after the card
- **WHEN** the approved call runs
- **THEN** the result is `srv-test is connected at another address: https://srv-test.test/mcp.`, and `srv-test`
  keeps its tools and their states

### Requirement: The list tells what every connector waits for

`connectors_list` SHALL answer `No MCP server is connected.` when none is kept, else, by name, a line `<name> —
<title>, <where>`, then ` <tool>: <state>` for every tool Duq offers of it, `asks` without a decision. `<where>` is
the address, or `runs beside Duq: <type> <identifier> <version>`. One not connected SHALL end its line with `, waits
for a key`, else `, waits for a sign-in` when a link is kept, else `, not connected`; one whose server fails, with `,
did not answer: <cause>`.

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
- **GIVEN** the connected connector `notes` titled `Notes`, of the npm package `@example/notes` `1.2.0`, with no tool
- **WHEN** `connectors_list` is called
- **THEN** its text is `notes — Notes, runs beside Duq: npm @example/notes 1.2.0`

### Requirement: The port connectors.Store

`connectors.Store` SHALL keep the connectors, their transport `streamable-http`, `sse`, or `stdio` for a package
server, and nothing a server says of a tool. `Add`, `Get` and `SetSignIn` are as `connector-identified` left them.
`Remove` deletes the connector given with the decisions about its tools and with the secrets kept for its identity,
as one change; one that is gone is no error. `List` returns all by name, each with the owner's decisions about its
tools by the tool's name, as one read.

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

### Requirement: The port connectors.Registry

`connectors.Registry` SHALL be where a server is found by its name, by two methods. `Search` returns the active
servers whose name has the words, each with every remote and every package the registry gives; `Get` returns the
latest version of one server, or an error when the registry does not hold it or it is not active. Which remote or
package Duq connects SHALL be decided by the manager.

#### Scenario: Pipeline: The client of the registry keeps the active servers with their remotes
- **WHEN** the client of `internal/connectors/registry` searches a registry that answers an active entry with two
  remotes and a deleted one, and gets the deleted one
- **THEN** the search returns the active entry with both remotes and their headers, and the get returns an error

#### Scenario: Pipeline: The client of the registry keeps the packages of an entry
- **WHEN** the client of `internal/connectors/registry` searches a registry that answers an active entry with no
  remote and the packages npm `@example/notes` and `oci`
- **THEN** the search returns the entry with both packages, each with its type, identifier, version, transport,
  arguments and variables

#### Scenario: Pipeline: The registry in memory and the client of the registry keep one contract
- **WHEN** the suite of the port `Registry` of `connectorstest` runs against the registry in memory and against the
  client of `internal/connectors/registry` over a registry of the test
- **THEN** every case passes for both: a search returns the entries whose name has the words, with their titles,
  descriptions and remotes; a get returns the entry of a name; a get of a name the registry does not hold is an
  error; and a registry that fails is the error of both methods

### Requirement: What external-connectors stores
The capability SHALL store the connectors in `connectors` and the owner's decisions in `connector_tools`, which exist
because both survive a restart; `connectors.id` is the identity a decision and a secret are of. It SHALL keep one
secret per connector, `connector/<identity>`: the values the owner gave, by the header's or the variable's name.
Nothing a server says of its tools SHALL be stored: the list is held in memory and read again after a restart.

#### Scenario: Pipeline: The store of connectors keeps its contract on Postgres
- **GIVEN** the tables as the migrations leave them, the last being the one of `local-connectors`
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
      package      json,
      env          json        NOT NULL DEFAULT '[]'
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

#### Scenario: Pipeline: A package and its variables are kept
- **GIVEN** a connector with the package npm `@example/notes` `1.2.0`, the argument `serve` and the variable `A`
- **WHEN** it is added to the store and read again
- **THEN** it has the same package, argument and variable, the transport `stdio` and no address

### Requirement: The libraries of external-connectors

The servers SHALL be spoken to by `github.com/modelcontextprotocol/go-sdk` (its sessions and its streamable HTTP,
SSE and command transports), only in `internal/connectors/mcp`; the tables by `github.com/jackc/pgx/v5`, only in
`internal/connectors/postgres`; the arguments of a managing tool SHALL be checked by
`github.com/google/jsonschema-go` through `internal/toolschema`. The client of the registry is written by hand on
`net/http`: two `GET` requests of JSON.

#### Scenario: Pipeline: A call reaches a server through the SDK's session
- **WHEN** the client of `internal/connectors/mcp` calls a tool of a server of the streamable HTTP transport, and
  reads the tools of one of the SSE transport
- **THEN** the first server receives `tools/call` with the tool's name and arguments, and the second answers its
  tools
