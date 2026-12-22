## ADDED Requirements

### Requirement: A new connector is kept once there is something to keep

A connection of a server that is not kept SHALL write its connector only when there is something to keep: when it
waits for a key, when the link of its sign-in is given, or when the server answered with its tools. A connection of
such a server that fails SHALL write nothing and delete nothing. A connector that was kept when its connection began
and fails before a sign-in link SHALL be removed with its secrets.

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

## MODIFIED Requirements

### Requirement: The port connectors.Store

`connectors.Store` SHALL keep the connectors by five methods. `Add` keeps a connector, not connected, its sign-in
begun or not as given, and changes nothing when its name is kept. `Get` returns a connector, `List` every connector
by name, `Remove` deletes one with its tools, and `SetSigningIn` keeps whether its sign-in began; the three return
`ErrNotFound` for an absent name. A transport is `streamable-http` or `sse`; `Connected` and `SigningIn` SHALL be set by the store
alone, never from JSON.

#### Scenario: Pipeline: The store of connectors keeps its contract in memory
- **WHEN** the contract suite of `connectorstest` runs against the store in memory
- **THEN** every case passes: a connector added is read back not connected, a taken name keeps the first connector
  as it was, the list is by name, a removed connector and its tools are `ErrNotFound`, a connector added with its sign-in begun is read
  back and listed so, a sign-in is set begun and ended, and a sign-in set for an absent connector is `ErrNotFound`

### Requirement: The port connectors.ToolStore

`connectors.ToolStore` SHALL keep the tools of a connector by three methods. `ReplaceTools` gives `replace` the
present tools, keeps what it returns, marks the connector connected and ends its sign-in, as one change no `SetState`
falls into. `Tools` returns the tools by position. `SetState` sets the state of the kept tools among those it is
named; a name that is not kept changes nothing. Each returns `ErrNotFound` for a connector that is not kept.

#### Scenario: Pipeline: The store of tools keeps its contract in memory
- **WHEN** the contract suite of `connectorstest` runs against the store in memory
- **THEN** every case passes: the tools set are read back by position, `replace` is given the present tools, a
  state is set for the named tools that are kept, a state set before a replacement that reorders the tools and one
  set after it both land on the tool of that name, a replacement of the tools of a connector whose sign-in began
  leaves it connected with its sign-in ended, and each method of an absent connector is `ErrNotFound`

### Requirement: What external-connectors stores

The capability SHALL store the connectors in the table `connectors`, which exists because a connection survives a
restart, and their tools in `connector_tools`, which exists because the model is given the definitions as they
were kept and because each tool's state is the owner's. It SHALL keep one secret per connector, `connector/<name>`:
a JSON object of the values the owner gave, by the header's name. Nothing else is stored, and no column is kept
that nothing reads.

#### Scenario: Pipeline: The store of connectors keeps its contract on Postgres
- **GIVEN** the tables as the migrations leave them: `0002_connectors.sql`, the one that drops
  `connectors.created_at`, and `0005_connectors_signing_in.sql`
  ```sql
  CREATE TABLE connectors (
      name         text        PRIMARY KEY,
      title        text        NOT NULL,
      url          text        NOT NULL,
      transport    text        NOT NULL,
      headers      json        NOT NULL,
      connected_at timestamptz,
      signing_in   boolean     NOT NULL DEFAULT false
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
  secrets whose deletions fail
- **WHEN** it is connected again
- **THEN** the connection returns the store's error, and no text that begins with `<title> did not sign in: `

#### Scenario: The owner connects, uses and removes a server after the faults are closed
- **GIVEN** the production installation with the new version deployed
- **WHEN** the owner connects a server that asks for a sign-in and signs in, asks Duq something its tool answers and
  approves the card, sends `/connectors`, and removes the server
- **THEN** Duq tells the connection with its tools, the answer holds what the server returned, the list names the
  server, and after the removal `/connectors` no longer names it
