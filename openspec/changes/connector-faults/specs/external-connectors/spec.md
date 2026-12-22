## REMOVED Requirements

### Requirement: What the manager offers the composition root

**Reason**: Its scenario `Pipeline: A shipped server Duq cannot connect stops the manager` pins the checks of the
shipped list at the start and the file `cmd/duq/featured.json`; the list becomes a Go literal, and a check of a
literal at every start shows nothing.

**Migration**: Replaced by `The manager is built of its ports and the shipped list`, which keeps the scenario of
the provider's contract. A shipped server Duq cannot connect is refused at its connection, as
`A connection that fails is told with its cause` states for any server.

## ADDED Requirements

### Requirement: A failure of Duq's own store is the core's failure

A failure of the store of connectors or of the store of secrets — at an action, inside a call of a server, or while
a failed connection is undone — SHALL be returned as an error of the core. It SHALL NOT be told as
`did not connect`, `did not answer` or `did not sign in`, and SHALL NOT delete a connector, its tools or its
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
- **GIVEN** a server that answers 401 and cannot be signed in to, and a store of secrets whose deletions fail
- **WHEN** it is connected
- **THEN** the connection returns the store's error, and no text that begins with `<title> did not sign in: `

#### Scenario: The owner connects, uses and removes a server after the faults are closed
- **GIVEN** the production installation with the new version deployed
- **WHEN** the owner connects a server that asks for a sign-in and signs in, asks Duq something its tool answers and
  approves the card, sends `/connectors`, and removes the server
- **THEN** Duq tells the connection with its tools, the answer holds what the server returned, the list names the
  server, and after the removal `/connectors` no longer names it

### Requirement: The manager is built of its ports and the shipped list

`internal/connectors/manager` SHALL offer `New`, which is given its ports, the shipped servers, the sign-ins and
its configuration, and returns the manager; `NewProvider`, the `tools.Provider` of the managing tools and of the
kept tools; and `Commands`, the values of the port `command` for `connect`, `connectors` and `key`. The shipped
servers SHALL be a Go literal of `cmd/duq`, written with the transports' constants: no file is read for them and
nothing checks them at the start.

#### Scenario: Pipeline: The provider of the connectors keeps the contract of a tools provider
- **WHEN** the contract suite of `toolstest` runs against the provider over the ports in memory
- **THEN** every case passes

#### Scenario: The shipped servers are offered after the list became code
- **GIVEN** the production installation with the new version deployed
- **WHEN** the owner sends `/connect`, then `/connect deepwiki`
- **THEN** the first answer has the line of every shipped server that is not connected, of `context7`, `deepwiki`,
  `microsoft-learn`, `huggingface`, `cloudflare-docs` and `gitmcp`, and the second says that DeepWiki is connected
  and names its tools

## MODIFIED Requirements

### Requirement: external-connectors is built of these packages

The capability SHALL be built of `internal/connectors` (the ports and their values), with below it `manager`
(the application: the actions, the catalogue, the vault, the provider of the tools, the commands), `postgres` (the
two stores), `mcp` (the client of the servers), `registry` (the registry's client) and `connectorstest`
(the contracts and the ports in memory). A rule of the capability SHALL be written in the manager alone, and the
manager SHALL ask the registry through its catalogue alone.

#### Scenario: Pipeline: A refresh keeps the state of an unchanged tool by the manager's rule
- **GIVEN** the stores in memory, and a connector whose tool `a` is `free` and unchanged and whose tool `b` changed
- **WHEN** the manager refreshes it
- **THEN** the store is given `a` as `free` and `b` as `asks` and keeps what it was given, and the text names `b`
  as changed

### Requirement: The port connectors.ToolStore

`connectors.ToolStore` SHALL keep the tools of a connector by three methods. `ReplaceTools` gives `replace` the
present tools, keeps what it returns and marks the connector connected, as one change no `SetState` falls into.
`Tools` returns the tools by position. `SetState` sets the state of the kept tools among those it is named; a name
that is not kept changes nothing. Each returns `ErrNotFound` for a connector that is not kept.

#### Scenario: Pipeline: The store of tools keeps its contract in memory
- **WHEN** the contract suite of `connectorstest` runs against the store in memory
- **THEN** every case passes: the tools set are read back by position, `replace` is given the present tools, a
  state is set for the named tools that are kept, a state set before a replacement that reorders the tools and one
  set after it both land on the tool of that name, and each method of an absent connector is `ErrNotFound`

### Requirement: The port connectors.Servers

`connectors.Servers` SHALL be what Duq asks of a connected server, by three methods. `Tools` returns the tools the
server lists, every page. `Call` calls one tool with its arguments. `SignIn` is stated in `connector-sign-in`.
Each SHALL return `ErrUnauthorized` for a server that answered 401, an error that wraps `ErrTooLarge` for a
response past the client's bound, and an error whose chain holds the error the server's `Grants` returned.

#### Scenario: Pipeline: The client of the servers names what a server answered
- **WHEN** the client of `internal/connectors/mcp` reads the tools of a server of two pages, of one that answers
  401, and of one whose response is past the bound
- **THEN** it returns the tools of both pages, sent the server's headers; `ErrUnauthorized`; and an error for which
  `errors.Is(err, ErrTooLarge)` holds

#### Scenario: Pipeline: The servers in memory and the client of the servers keep one contract
- **WHEN** the suite of the port `Servers` of `connectorstest` runs against the servers in memory and against the
  client of `internal/connectors/mcp` over a server of the test
- **THEN** every case passes for both: the tools a server lists are returned; a call returns the server's result
  for the tool and the arguments it was sent; a server that answers 401 is `ErrUnauthorized`; a sign-in over `sse`
  is `ErrNoSignIn`; a sign-in gives `fetch` a link with its state, keeps the grant by `Keep` and returns the tools;
  and `errors.Is` finds the error of a `Keep` that fails in the error of the sign-in

#### Scenario: Pipeline: A renewal the store fails is the call's error
- **GIVEN** a kept grant whose token has expired, and `Grants` whose `Renew` returns an error of its own
- **WHEN** the client of `internal/connectors/mcp` calls a tool
- **THEN** `errors.Is` finds that error in the error of the call, and the error is not `ErrUnauthorized`

### Requirement: The port connectors.Registry

`connectors.Registry` SHALL be where a server is found by its name, by two methods. `Search` returns the active
servers whose name has the words, each with every remote the registry gives; `Get` returns the latest version of
one server, or an error when the registry does not hold it or it is not active. Which remote Duq connects SHALL be
decided by the manager.

#### Scenario: Pipeline: The client of the registry keeps the active servers with their remotes
- **WHEN** the client of `internal/connectors/registry` searches a registry that answers an active entry with two
  remotes and a deleted one, and gets the deleted one
- **THEN** the search returns the active entry with both remotes and their headers, and the get returns an error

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
a JSON object of the values the owner gave, by the header's name. Nothing else is stored, and no column is kept
that nothing reads.

#### Scenario: Pipeline: The store of connectors keeps its contract on Postgres
- **GIVEN** the tables as the migrations leave them, `0002_connectors.sql` and the one of this change that drops
  `connectors.created_at`
  ```sql
  CREATE TABLE connectors (
      name         text        PRIMARY KEY,
      title        text        NOT NULL,
      url          text        NOT NULL,
      transport    text        NOT NULL,
      headers      json        NOT NULL,
      connected_at timestamptz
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
