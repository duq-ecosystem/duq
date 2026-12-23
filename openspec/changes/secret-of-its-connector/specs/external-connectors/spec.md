## MODIFIED Requirements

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
