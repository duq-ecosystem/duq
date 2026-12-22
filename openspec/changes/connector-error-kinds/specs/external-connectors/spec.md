## ADDED Requirements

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

## MODIFIED Requirements

### Requirement: The port connectors.Servers

`Tools`, `Call` and `SignIn` (`connector-sign-in`) of `connectors.Servers` SHALL each return one of three: the
result; a `connectors.Failure` with its cause, of the kind `Refused` for a 401, `Answered` for an answer Duq cannot
go on with, `Unreachable` for none; or an error, Duq's own failure, a session without any exchange included. The
cause of a response past the bound SHALL wrap `ErrTooLarge`. An error another requirement names for what a server
did is that cause.

#### Scenario: Pipeline: The client of the servers names what a server answered
- **WHEN** the client of `internal/connectors/mcp` reads the tools of a server of two pages, of one that answers
  401, and of one whose response is past the bound
- **THEN** it returns the tools of both pages, sent the server's headers; a failure of the kind `Refused`; and a
  failure of the kind `Answered` for whose cause `errors.Is(cause, ErrTooLarge)` holds

#### Scenario: Pipeline: The servers in memory and the client of the servers keep one contract
- **WHEN** the suite of the port `Servers` of `connectorstest` runs against the servers in memory and against the
  client of `internal/connectors/mcp` over a server of the test
- **THEN** every case passes for both: the tools a server lists are returned; a call returns the server's result
  for the tool and the arguments it was sent; a server that answers 401 is a failure of the kind `Refused`; a server
  that answers with an error of its own is one of the kind `Answered`; a server that cannot be reached is one of the
  kind `Unreachable`; a sign-in over `sse` is a failure whose cause is `ErrNoSignIn`; a sign-in gives `fetch` a link
  with its state, keeps the grant by `Keep` and returns the tools; a `RefusalError` of `fetch` is the cause of the
  sign-in's failure; and the error of a `Keep` that fails, and of a `fetch` that fails otherwise, is in the error of
  the sign-in, which returns no failure

#### Scenario: Pipeline: A renewal the store fails is the call's error
- **GIVEN** a kept grant whose token has expired, and `Grants` whose `Renew` returns an error of its own
- **WHEN** the client of `internal/connectors/mcp` calls a tool
- **THEN** `errors.Is` finds that error in the error of the call, and the call returns no failure

#### Scenario: Pipeline: A sign-in names a response past the bound as every method does
- **GIVEN** the client of `internal/connectors/mcp` with a bound of 10 bytes, and a server that asks for no sign-in
- **WHEN** `SignIn` is called for it
- **THEN** no code is fetched, and the cause of the failure is
  `answered with more than 10 bytes: the answer is longer than Duq reads`, in which `errors.Is` finds `ErrTooLarge`

#### Scenario: Pipeline: An answer that is not one of MCP is the server's failure
- **GIVEN** a server that answers every request with the status 200 and a page of HTML
- **WHEN** the client of `internal/connectors/mcp` reads its tools
- **THEN** it returns a failure of the kind `Answered` and no error

### Requirement: A failure is told as what it is

The manager SHALL return a failure of the core as an error and tell only a failure of the server as text. An
answered call SHALL be its result whatever the close of its session returns. A removal SHALL end the wait of the
connector's sign-in, delete its secrets, then its row with its tools: two ports no transaction spans, in the order
that leaves no secret without its connector. A sign-in its removal ended SHALL tell nothing. A cut result SHALL be
valid UTF-8.

#### Scenario: Pipeline: A refresh fails as the core when the core fails

- **WHEN** the store of secrets fails at a refresh
- **THEN** the refresh returns the error, and no text that the server did not answer

#### Scenario: Pipeline: A name is not free when the store fails

- **WHEN** the store of connectors fails while a name is checked
- **THEN** the connection returns the error

#### Scenario: Pipeline: A removal that fails keeps no secret without its connector

- **WHEN** the store of secrets fails at a removal
- **THEN** the connector is still kept

#### Scenario: Pipeline: A removal that fails after the secrets is finished by the next
- **GIVEN** a connector `srv` with the secrets `connector/srv` and `oauth/srv`, and a store of connectors whose
  first deletion fails
- **WHEN** `srv` is removed twice
- **THEN** the first removal returns the store's error and leaves `srv` kept with neither secret, and the second
  answers `<title> is removed.` and leaves no connector `srv`

#### Scenario: Pipeline: A removed connector ends its sign-in silently

- **WHEN** a connector with a sign-in under way is removed
- **THEN** the owner is told only that it is removed, and the connector is dropped once

#### Scenario: Pipeline: A result is cut between characters

- **WHEN** the bound of a result falls inside a character of several bytes
- **THEN** the kept text ends before that character

### Requirement: A new connector is kept once there is something to keep

A connection of a server that is not kept SHALL write its connector only when there is something to keep: when it
waits for a key, when the link of its sign-in is given, or when the server answered with its tools. A connection of
such a server that fails SHALL write nothing and delete nothing. A connector that was kept when its connection began
SHALL be removed with its secrets only when its server refused it — answered 401 — and its sign-in ended before a
link; one whose server could not be reached, or answered what Duq cannot go on with, SHALL stay kept with its
secrets and its sign-in under way.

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

### Requirement: The key is kept past the model

`/key <name> <key>` SHALL be a command of the core. It SHALL keep, in the secret `connector/<name>`, the header's
value — the key, or the declared value with its placeholder replaced by the key — and finish the connection. The key
SHALL NOT reach the journal, the model or the table `connectors`. A connection after the key SHALL keep neither the
connector nor the secret only when the server refuses it, a 401 without a sign-in link; any other failure keeps
both.

#### Scenario: A server with a key is connected
- **WHEN** the owner asks Duq to connect a server of the registry that declares a required header with a placeholder, approves
  the card, and sends the `/key <name> <key>` Duq asked for
- **THEN** the core answers that the server is connected and names its tools
- **AND** the journal holds no event with the key

#### Scenario: Pipeline: The key fills the declared value
- **GIVEN** a waiting connector `srv` whose required header `Authorization` declares the value
  `Bearer {token}`
- **WHEN** the owner sends `/key srv abc`
- **THEN** the secret `connector/srv` holds `Authorization` equal to `Bearer abc`, the tools are read with it, and
  the owner is sent the text of the connection
- **AND** the journal holds no input of the message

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

### Requirement: The list tells what every connector waits for

`connectors_list` SHALL answer `No MCP server is connected.` when none is kept, and otherwise, by the connectors'
names, a line `<name> — <title>, <address>`, each followed by a line `  <tool>: <state>` for every kept tool in the
server's order. The line of a connector that is not connected SHALL end by what is kept of it: `, waits for a key`
when a header asked of the owner has no kept value, else `, waits for a sign-in` when the link of a sign-in is kept,
else `, not connected`.

#### Scenario: Pipeline: The list names every connector with its tools and states
- **GIVEN** the connector `a` with the tools `x` (`free`) and `y` (`off`), and the connector `b` that waits for a key
- **WHEN** `connectors_list` is called
- **THEN** its text is `a — <title>, <address>`, `  x: free`, `  y: off` and `b — <title>, <address>, waits for a key`,
  one per line

#### Scenario: Pipeline: The list claims a sign-in only while its link is kept
- **GIVEN** the kept connector `srv`, titled `Srv`, that asks no key, whose connection ended with
  `Srv did not connect: ` and a cause because its server cannot be reached
- **WHEN** the connectors are listed, and again once the store holds the link of a sign-in for `srv`
- **THEN** the lists are `srv — Srv, https://srv.test/mcp, not connected` and
  `srv — Srv, https://srv.test/mcp, waits for a sign-in`
