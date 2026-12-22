## ADDED Requirements

### Requirement: A write names the connector it was read as

The store SHALL give a connector an identity when it keeps it, and give it to no other, one kept later under its name
included. Every write that follows a read of a connector — its tools, their states, its keys, its grant, the link of
its sign-in — SHALL name it by that identity and change nothing of a connector kept under its name since. An action
whose connector is gone SHALL answer `No MCP server is connected as <name>.` and keep nothing; it is no error of the
core.

#### Scenario: Pipeline: A key given while its connector is removed is kept nowhere
- **GIVEN** a connector `srv` that waits for a key, and a store that removes it once it was read
- **WHEN** the owner sends `/key srv abc`
- **THEN** the answer is `No MCP server is connected as srv.` without an error, no server is asked anything, and a
  server then connected as `srv` that asks for the same header waits for its key

#### Scenario: Pipeline: A key given while its connector is replaced reaches no server
- **GIVEN** a connector `srv` at `https://one.test/mcp` that waits for a key, and a store that, once `srv` was
  read, removes it and keeps a connector `srv` at `https://two.test/mcp` that asks for the same header
- **WHEN** the owner sends `/key srv abc`
- **THEN** the answer is `No MCP server is connected as srv.` without an error, the kept `srv` holds no key and
  waits for one, and neither server is asked anything

#### Scenario: Pipeline: A refresh that ends after its connector was replaced leaves the other as it is
- **GIVEN** a connected connector `srv` at `https://one.test/mcp` whose server has not yet answered a refresh
- **WHEN** `srv` is removed, a connector `srv` at `https://two.test/mcp` is kept with the tool `b` set to `free`,
  and the first server then answers with the tool `a`
- **THEN** the refresh answers `No MCP server is connected as srv.` without an error, and `srv` holds `b`, `free`,
  alone

#### Scenario: Pipeline: A call whose connector was replaced sends nothing
- **GIVEN** a connected connector `srv` at `https://one.test/mcp` with a kept key and the tool `find`, and a store
  that, once the connectors were listed, removes it and keeps a connector `srv` at `https://two.test/mcp` with a
  key of its own
- **WHEN** `srv_find` is called
- **THEN** the result is the error `No MCP server is connected as srv.`, there is no error, and neither server is
  asked anything

#### Scenario: A server is connected, used and removed after the connectors were identified
- **GIVEN** the production installation with the new version deployed
- **WHEN** the owner connects a server that asks for a key and sends the key, asks Duq something its tool answers
  and approves the card, removes the server, and connects it again
- **THEN** Duq tells the connection with its tools, the answer holds what the server returned, Duq tells the
  removal, and the second connection asks for the key again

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

### Requirement: The port connectors.SecretStore

`connectors.SecretStore` SHALL keep what a connector presents to its server by three methods, each of the connector it
is given, by its identity. `Secrets` returns the owner's values by the header's name and the grant, each empty when
none is kept. `SetKeys` replaces the values and leaves the grant; `SetGrant` replaces the grant and leaves the values.
Each returns `ErrNotFound` for a connector that is not kept. A removal removes both with the connector.

#### Scenario: Pipeline: The store of a connector's secrets keeps its contract in memory
- **WHEN** the contract suite of `connectorstest` runs against the store in memory
- **THEN** every case passes: a connector added holds no key and no grant, keys set are read back and leave the
  grant, a grant set is read back and leaves the keys, each method of a removed connector is `ErrNotFound`, a
  connector added under the name of a removed one that held both holds neither, and a key and a grant set for the
  removed one are `ErrNotFound` and leave the one kept under its name with neither

### Requirement: A failure of the core is an error, and a failure of a server is text

The manager SHALL return a failure of the core as an error and tell only a failure of the server as text. An
answered call SHALL be its result whatever the close of its session returns. A removal SHALL end the wait of the
connector's sign-in, then delete its row, with its tools, its keys and its grant, as one change of the store. A
sign-in its removal ended SHALL tell nothing. A cut result SHALL be valid UTF-8.

#### Scenario: Pipeline: A refresh fails as the core when the core fails

- **WHEN** the store fails to read the connector's secrets at a refresh
- **THEN** the refresh returns the error, and no text that the server did not answer

#### Scenario: Pipeline: A name is not free when the store fails

- **WHEN** the store of connectors fails while a name is checked
- **THEN** the connection returns the error

#### Scenario: Pipeline: A removal that fails keeps no secret without its connector

- **GIVEN** a connector `srv` with a tool, a kept key and a kept grant, and a store whose deletion fails
- **WHEN** `srv` is removed
- **THEN** the removal returns the store's error, and `srv` is still kept with its tool, its key and its grant

#### Scenario: Pipeline: A removed connector ends its sign-in silently

- **WHEN** a connector with a sign-in under way is removed
- **THEN** the owner is told only that it is removed, and the connector is dropped once

#### Scenario: Pipeline: A result is cut between characters

- **WHEN** the bound of a result falls inside a character of several bytes
- **THEN** the kept text ends before that character

## MODIFIED Requirements

### Requirement: The port connectors.Store

`connectors.Store` SHALL keep the connectors. `Add` keeps a connector, not connected, and returns it with its
identity; a kept name stays as it is, and its connector is returned. `Get` returns one by its name, `List` all by name
with their tools, as one read. `Remove` deletes the connector given with its tools and secrets; one that is gone is no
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

The capability SHALL store the connectors in `connectors` and their tools in `connector_tools`. `connectors.id` is the
identity: a name is given again after a removal. `sealed_keys`, the owner's values by the header's name, and
`sealed_grant`, the sign-in, are JSON objects sealed as `secrets` seals, under `connector/<name>` and `oauth/<name>`,
null when there is none: columns, so that they are written to and deleted with one connector. `secrets` SHALL hold no
row of a connector.

#### Scenario: Pipeline: The store of connectors keeps its contract on Postgres
- **GIVEN** the tables as the migrations leave them: `0002_connectors.sql`, the one that drops
  `connectors.created_at`, `0005_connectors_sign_in.sql` and `0006_connectors_identified.sql`
  ```sql
  CREATE TABLE connectors (
      name         text        PRIMARY KEY,
      title        text        NOT NULL,
      url          text        NOT NULL,
      transport    text        NOT NULL,
      headers      json        NOT NULL,
      connected_at timestamptz,
      sign_in      text        NOT NULL DEFAULT '',
      id           bigint      GENERATED ALWAYS AS IDENTITY UNIQUE,
      sealed_keys  bytea,
      sealed_grant bytea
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

#### Scenario: Pipeline: A connector's key and grant are not stored readable
- **GIVEN** the adapter of Postgres on the database of the integration tests, and a kept connector
- **WHEN** the key `abc-secret` of a header and a grant that holds `tok-secret` are kept for it and read back
- **THEN** the values read are those kept, and no column of its row contains `abc-secret` or `tok-secret`

#### Scenario: A connection survives a restart
- **GIVEN** `context7` connected on production with its tools `free`
- **WHEN** the stack is started again
- **THEN** `/connectors` lists `context7` with its tools `free`

#### Scenario: The secrets of the connectors are moved into their rows
- **GIVEN** the production installation with a server connected by a key and a server the owner signed in to,
  both before the new version
- **WHEN** the new version is deployed, and the owner asks Duq something a tool of each server answers
- **THEN** both tools answer and the owner is asked for no key and no sign-in, the table `secrets` read with
  `psql` holds no row whose name begins with `connector/` or `oauth/`, and no column of `connectors` contains the
  key

### Requirement: The key is kept past the model

`/key <name> <key>` SHALL be a command of the core. It SHALL keep, among the keys of the connector `<name>`, the
header's value — the key, or the declared value with its placeholder replaced by the key — and finish the
connection. The key SHALL NOT reach the journal, the model or a column of `connectors` that is not sealed. A
connection after the key SHALL keep neither the connector nor its key only when the server refuses it, a 401
without a sign-in link; any other failure keeps both.

#### Scenario: A server with a key is connected
- **WHEN** the owner asks Duq to connect a server of the registry that declares a required header with a
  placeholder, approves the card, and sends the `/key <name> <key>` Duq asked for
- **THEN** the core answers that the server is connected and names its tools
- **AND** the journal holds no event with the key

#### Scenario: Pipeline: The key fills the declared value
- **GIVEN** a waiting connector `srv` whose required header `Authorization` declares the value
  `Bearer {token}`
- **WHEN** the owner sends `/key srv abc`
- **THEN** the keys of `srv` hold `Authorization` equal to `Bearer abc`, the tools are read with it, and
  the owner is sent the text of the connection
- **AND** the journal holds no input of the message

#### Scenario: Pipeline: A connection that fails after the key keeps neither the connector nor its key
- **GIVEN** a waiting connector `srv` whose server refuses the key and cannot be signed in to
- **WHEN** the owner sends `/key srv abc`
- **THEN** the text begins with `<title> did not sign in: `, and no connector `srv` is kept

#### Scenario: Pipeline: A server that cannot be reached after the key keeps the connector and its key
- **GIVEN** a waiting connector `srv` whose server cannot be reached
- **WHEN** the owner sends `/key srv abc`
- **THEN** the text begins with `<title> did not connect: `, and the connector `srv` is kept with the key

### Requirement: A new connector is kept once there is something to keep

A connection of a server that is not kept SHALL write its connector only when there is something to keep: when it
waits for a key, when the link of its sign-in is given, or when the server answered with its tools. A connection of
such a server that fails SHALL write nothing and delete nothing. A connector that was kept when its connection began
SHALL be removed, with its keys and its grant, only when its server refused it — answered 401 — and its sign-in
ended before a link; one whose server could not be reached, or answered what Duq cannot go on with, SHALL stay kept
with its keys, its grant and its sign-in under way.

#### Scenario: Pipeline: A new server that fails was never kept
- **GIVEN** a server that is not kept and whose tools cannot be read, a second one that answers 401 and cannot be
  signed in to, and a store that counts its writes
- **WHEN** each is connected
- **THEN** the texts begin with `<title> did not connect: ` and `<title> did not sign in: `, and the store was
  asked to add nothing, to remove nothing and to keep no key and no grant

#### Scenario: Pipeline: A new server is kept after it answered
- **GIVEN** a server that is not kept and lists the tool `find`
- **WHEN** it is connected
- **THEN** no connector is kept at the moment the server is asked for its tools, and afterwards the store holds the
  connector connected with `find`

#### Scenario: Pipeline: A kept connector whose server does not answer stays kept
- **GIVEN** a connector `srv` kept and not connected, with a kept key, whose server cannot be reached
- **WHEN** `srv` is connected again
- **THEN** the text begins with `<title> did not connect: `, and the connector `srv` is still kept with its key

### Requirement: A connector removed while it is used is told as not connected

When a connector is removed while an action on it is under way, the action SHALL answer
`No MCP server is connected as <name>.` and keep nothing. The manager SHALL say so from the store's `ErrNotFound`
alone, in one place for the actions that name a connector and in one for the call of a server's tool. The list of
the connectors and the tools given to the model SHALL each be made of one read of the connectors with their tools;
the list SHALL leave out a connector that waits for a key and is removed while the list is made. A removal of a
connector removed meanwhile SHALL answer as a removal. A call of a tool whose connector is removed while the call
renews its grant SHALL answer as any action on a removed connector. None of these SHALL be an error of the core.

#### Scenario: Pipeline: A connector removed during its refresh is told as not connected
- **GIVEN** a connected connector `srv` whose server has not yet answered a refresh
- **WHEN** `srv` is removed, and the server then answers
- **THEN** the refresh answers `No MCP server is connected as srv.` without an error, and `srv` is not kept

#### Scenario: Pipeline: A connector removed during its connection is told as not connected
- **GIVEN** a connector `srv` kept and not connected, whose server has not yet answered the connection
- **WHEN** `srv` is removed, and the server then answers
- **THEN** the connection answers `No MCP server is connected as srv.` without an error, and `srv` is not kept

#### Scenario: Pipeline: The connectors and their tools are listed by one read
- **GIVEN** the connected connectors `one` and `two`, and a store that counts what it is asked
- **WHEN** `/connectors` is answered, and when the tools are given to the model
- **THEN** each asked the store for the list once and for nothing else, and names the tools of both

#### Scenario: Pipeline: A connector removed while the lists are read is left out
- **GIVEN** the connector `one` that waits for a key and the connected connector `two`, and a store that removes
  `one` once the connectors were listed
- **WHEN** `/connectors` is answered
- **THEN** there is no error, and `two` alone is named

#### Scenario: Pipeline: A connector removed before its tools are set is told as not connected
- **GIVEN** a connected connector `srv`, and a store that removes it once it was read
- **WHEN** its tools are set to `free`, or the card of `connectors_set_tools` is made for it
- **THEN** the answer is `No MCP server is connected as srv.` without an error

#### Scenario: Pipeline: A connector removed twice at once is removed
- **GIVEN** a connected connector `srv` titled `Srv`, and a store that removes it once it was read
- **WHEN** `srv` is removed
- **THEN** the answer is `Srv is removed.` without an error

#### Scenario: Pipeline: A sign-in removed before a call renews it is the call's failure
- **GIVEN** a connected connector `srv` with a kept grant, and a server whose call renews the grant after `srv`
  was removed
- **WHEN** its tool is called
- **THEN** the call returns the error result `No MCP server is connected as srv.` and no error, and no grant is
  kept

### Requirement: A failure of Duq's own store is the core's failure

A failure of the store of connectors — at an action, inside a call of a server, or while a kept connector whose
connection failed is removed — SHALL be returned as an error of the core. It SHALL NOT be told as
`did not connect`, `did not answer` or `did not sign in`, and SHALL NOT delete a connector, its tools, its keys or
its grant.

#### Scenario: Pipeline: A store that fails while a call renews its token is the call's error
- **GIVEN** a connected connector with a kept grant, a server whose call renews the grant, and a store whose
  writes of a grant fail
- **WHEN** one of its tools is called
- **THEN** the call returns the store's error and no result, and the connector, its tools and its grant are as
  they were

#### Scenario: Pipeline: A store that fails while the tools are read keeps the connector
- **GIVEN** a connector kept and not connected, with a kept grant, a server whose listing renews the grant, and a
  store whose writes of a grant fail
- **WHEN** it is connected again
- **THEN** the connection returns the store's error and no text, and the connector is still kept with its grant

#### Scenario: Pipeline: A store that fails while a failed connection is undone is the request's error
- **GIVEN** a connector kept and not connected whose server answers 401 and cannot be signed in to, and a store
  whose deletions fail
- **WHEN** it is connected again
- **THEN** the connection returns the store's error, and no text that begins with `<title> did not sign in: `

#### Scenario: The owner connects, uses and removes a server after the faults are closed
- **GIVEN** the production installation with the new version deployed
- **WHEN** the owner connects a server that asks for a sign-in and signs in, asks Duq something its tool answers and
  approves the card, sends `/connectors`, and removes the server
- **THEN** Duq tells the connection with its tools, the answer holds what the server returned, the list names the
  server, and after the removal `/connectors` no longer names it

### Requirement: external-connectors is built of these packages

The capability SHALL be built of `internal/connectors` (the ports and their values), with below it `manager`
(the application: the actions, the catalogue, the vault, the provider of the tools, the commands), `postgres` (the
stores), `mcp` (the client of the servers), `registry` (the registry's client) and `connectorstest`
(the contracts and the ports in memory). A rule of the capability SHALL be
written in the manager alone, and the manager SHALL ask the registry through its catalogue alone.

#### Scenario: Pipeline: A refresh keeps the state of an unchanged tool by the manager's rule
- **GIVEN** the stores in memory, and a connector whose tool `a` is `free` and unchanged and whose tool `b` changed
- **WHEN** the manager refreshes it
- **THEN** the store is given `a` as `free` and `b` as `asks` and keeps what it was given, and the text names `b`
  as changed

### Requirement: The packages of external-connectors import only what they are allowed

Besides the standard library: `internal/connectors` SHALL import `internal/tools` only; the manager
`internal/connectors`, `internal/command`, `internal/tools` and `internal/toolschema`;
`postgres` `internal/connectors`, `internal/secrets`, for the names its values are sealed under, and `pgx`; `mcp`
`internal/connectors`, `internal/tools`, `internal/version`, the MCP Go SDK and `golang.org/x/oauth2`; `registry`
`internal/connectors`; `connectorstest` `internal/connectors` and `internal/tools`.

#### Scenario: Pipeline: The import rules of the connectors hold
- **WHEN** `golangci-lint run` checks the repository
- **THEN** `depguard` reports nothing for the files under `internal/connectors`, each package under a strict list
  that allows exactly the imports above

## REMOVED Requirements

### Requirement: A failure is told as what it is

**Reason**: Its text fixed the removal as two calls over two ports, "in the order that leaves no secret without its
connector", and one of its scenarios held the removal a failure left half done. The removal is one change of the
store now.

**Migration**: `A failure of the core is an error, and a failure of a server is text` states the same rule with
the removal as one change, and keeps every other scenario under its title.
