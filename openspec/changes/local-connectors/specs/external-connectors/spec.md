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
- **THEN** its text has the line of `context7`, then the line of `io.example/docs` with `(needs a key)`, and no other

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
- **THEN** its line begins with `io.example/docs — io.example/docs: `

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

`connectors_list` SHALL answer `No MCP server is connected.` when none is kept, and otherwise, by the connectors'
names, a line `<name> — <title>, <where>` that ends with `, waits for a key` or `, waits for a sign-in` for a
connector that is not connected, each followed by a line `  <tool>: <state>` for every kept tool in the server's
order. `<where>` SHALL be the address, or `runs beside Duq: <type> <identifier> <version>` for a package server.

#### Scenario: Pipeline: The list names every connector with its tools and states
- **GIVEN** the connector `a` with the tools `x` (`free`) and `y` (`off`), and the connector `b` that waits for a key
- **WHEN** `connectors_list` is called
- **THEN** its text is `a — <title>, <address>`, `  x: free`, `  y: off` and `b — <title>, <address>, waits for a key`,
  one per line

#### Scenario: Pipeline: The list names the package of a package server
- **GIVEN** the connector `notes` titled `Notes`, of the npm package `@example/notes` `1.2.0`, with no tool
- **WHEN** `connectors_list` is called
- **THEN** its text is `notes — Notes, runs beside Duq: npm @example/notes 1.2.0`

### Requirement: The port connectors.Store

`connectors.Store` SHALL keep the connectors by four methods. `Add` keeps a connector, not connected, and returns
`ErrExists` when its name is taken. `Get` returns the connector of a name, or `ErrNotFound`. `List` returns every
connector, by name. `Remove` deletes a connector with its tools, or returns `ErrNotFound`. A connector's transport
is `streamable-http`, `sse`, or `stdio` for a package server; whether it is connected SHALL be set by the store
alone, never from JSON.

#### Scenario: Pipeline: The store of connectors keeps its contract in memory
- **WHEN** the contract suite of `connectorstest` runs against the store in memory
- **THEN** every case passes: a connector added is read back not connected, a taken name is `ErrExists`, the list
  is by name, a removed connector and its tools are `ErrNotFound`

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

The capability SHALL store the connectors in the table `connectors`, which exists because a connection survives a
restart, and their tools in `connector_tools`, which exists because the model is given the definitions as they
were kept and because each tool's state is the owner's. It SHALL keep one secret per connector, `connector/<name>`:
a JSON object of the values the owner gave, by the header's or the variable's name. Nothing else is stored.

#### Scenario: Pipeline: The store of connectors keeps its contract on Postgres
- **GIVEN** the tables as the migrations `0002_connectors.sql`, `0004_connectors_created_at.sql` and the one of
  `local-connectors` leave them
  ```sql
  CREATE TABLE connectors (
      name         text        PRIMARY KEY,
      title        text        NOT NULL,
      url          text        NOT NULL,
      transport    text        NOT NULL,
      headers      json        NOT NULL,
      connected_at timestamptz,
      package      json,
      env          json        NOT NULL DEFAULT '[]'
  );

  CREATE TABLE connector_tools (
      connector    text    NOT NULL REFERENCES connectors (name) ON DELETE CASCADE,
      position     integer NOT NULL,
      name         text    NOT NULL,
      description  text    NOT NULL,
      input_schema json    NOT NULL,
      state        text    NOT NULL,
      PRIMARY KEY (connector, position)
  );
  ```
- **WHEN** the contract suite of the connectors' stores runs against the adapter of Postgres
- **THEN** every case passes

#### Scenario: A connection survives a restart
- **GIVEN** `context7` connected on production with its tools `free`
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
