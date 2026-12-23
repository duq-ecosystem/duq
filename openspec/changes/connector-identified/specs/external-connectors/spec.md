## ADDED Requirements

### Requirement: A write names the connector it was read as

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

#### Scenario: Pipeline: A refresh that ends after its connector was replaced leaves the other as it is
- **GIVEN** a connected connector `srv` at `https://one.test/mcp` whose server has not yet answered a refresh
- **WHEN** `srv` is removed, a connector `srv` at `https://two.test/mcp` is kept with the tool `b` set to `free`,
  and the first server then answers with the tool `a`
- **THEN** the refresh answers `No MCP server is connected as srv.` without an error, and `srv` holds `b`, `free`,
  alone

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

### Requirement: A secret is kept only for a connector that is kept

A key or a grant SHALL be written only for a connector the store keeps at the write: the write and the removal of a
connector take one place, in which a write asks the store for its connector first, and a removal deletes the
secrets, then the connector. A write for a connector that is gone SHALL write nothing and be answered as an action
whose connector is gone. No secret SHALL be left for a connector that is not kept.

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

### Requirement: A connector removed while it is used is no error of the core

When a connector is removed while an action on it is under way, the action SHALL answer `No MCP server is connected as
<name>.` and write nothing. The list of the connectors and the tools given to the model SHALL each be made of one read
of the connectors with their tools. A removal of a connector removed meanwhile SHALL answer as a removal. A call of a
tool whose sign-in is removed while the call renews it SHALL be the call's failure. None of these SHALL be an error of
the core.

#### Scenario: Pipeline: A connector removed during its refresh is told as not connected
- **GIVEN** a connected connector `srv` whose server has not yet answered a refresh
- **WHEN** `srv` is removed, and the server then answers
- **THEN** the refresh answers `No MCP server is connected as srv.` without an error, and `srv` is not kept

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

## MODIFIED Requirements

### Requirement: The port connectors.Store

`connectors.Store` SHALL keep the connectors. `Add` keeps a connector, not connected, and returns it with its
identity; a kept name stays as it is, and its connector is returned. `Get` returns one by its name, `List` all by name
with their tools, as one read. `Remove` deletes the connector given with its tools; one that is gone is no
error. `SetSignIn` is of the connector given; it and `Get` return `ErrNotFound`. The store alone SHALL set `ID`,
`Connected` and `SignIn`.

#### Scenario: Pipeline: The store of connectors keeps its contract in memory
- **WHEN** the contract suite of `connectorstest` runs against the store in memory
- **THEN** every case passes: a connector added is returned with an identity and read back with it, not connected,
  a taken name returns the first connector as it was, the list is by name with the tools of each connector by
  position, a removed connector is `ErrNotFound` by its name and its removal again is no error, a connector added
  under the name of a removed one has another identity and is not removed by the removal of the first, a
  connector added with a link is kept without it, a link set is returned and listed until it is set to none, a
  second link set while one is held returns the first and leaves it held, and a link set for a removed connector
  is `ErrNotFound` and leaves the connector kept under its name without one

### Requirement: The port connectors.ToolStore

`connectors.ToolStore` SHALL keep the tools of the connector it is given, by its identity, by three methods.
`ReplaceTools` gives `replace` the present tools, keeps what it returns, marks the connector connected and empties its
link, as one change no `SetState` falls into. `Tools` returns them by position. `SetState` sets the state of the kept
tools it is named. Each returns `ErrNotFound` for a connector that is not kept, and changes nothing kept under its
name.

#### Scenario: Pipeline: The store of tools keeps its contract in memory
- **WHEN** the contract suite of `connectorstest` runs against the store in memory
- **THEN** every case passes: the tools set are read back by position, `replace` is given the present tools, a
  state is set for the named tools that are kept, a state set before a replacement that reorders the tools and one
  set after it both land on the tool of that name, a replacement of the tools of a connector with the link of a
  sign-in leaves it connected with none, each method of a removed connector is `ErrNotFound`, and a replacement and
  a state set for a removed connector leave the tools and the states of the connector kept under its name as they
  were

### Requirement: What external-connectors stores

The capability SHALL store the connectors in the table `connectors`, which exists because a connection survives a
restart, and their tools in `connector_tools`. `connectors.id` is the connector's identity: it exists because a name
is given again after a removal. It SHALL keep one secret per connector, `connector/<identity>`: a JSON object of the
values the owner gave, by the header's name. Nothing else is stored, and no column is kept that nothing reads.

#### Scenario: Pipeline: The store of connectors keeps its contract on Postgres
- **GIVEN** the tables as the migrations leave them: `0002_connectors.sql`, the one that drops
  `connectors.created_at`, `0005_connectors_sign_in.sql` and the migration 6
  ```sql
  CREATE TABLE connectors (
      name         text        PRIMARY KEY,
      title        text        NOT NULL,
      url          text        NOT NULL,
      transport    text        NOT NULL,
      headers      json        NOT NULL,
      connected_at timestamptz,
      sign_in      text        NOT NULL DEFAULT '',
      id           text        NOT NULL UNIQUE DEFAULT gen_random_uuid()::text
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

#### Scenario: Pipeline: The secrets of the connectors kept before are sealed under their identities
- **GIVEN** a database as it was before the migration 6, with a connector `srv`, its secrets `connector/srv` and
  `oauth/srv`, and a secret `connector/gone` of no connector
- **WHEN** the migrations are applied
- **THEN** `srv` has an identity that is not its name, the store of secrets returns both values under the names of
  that identity, and nothing under `connector/srv`, `oauth/srv` and `connector/gone`

#### Scenario: The connectors kept before keep their keys and their sign-ins
- **GIVEN** the production installation with a server connected by a key and a server the owner signed in to,
  both before the new version
- **WHEN** the new version is deployed, and the owner asks Duq something a tool of each server answers
- **THEN** both tools answer, and the owner is asked for no key and no sign-in

## REMOVED Requirements

### Requirement: A connector removed while it is used is told as not connected
**Reason**: Its scenario `Pipeline: A connector removed while the lists are read is left out` told of two reads, and
the connectors and their tools are listed by one. Everything else it stated is stated by
`A connector removed while it is used is no error of the core`.
**Migration**: None.
