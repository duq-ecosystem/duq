## ADDED Requirements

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

## MODIFIED Requirements

### Requirement: A connection that fails is told with its cause

A connection that fails SHALL answer `<server> did not connect: <cause>` for a name the
registry does not hold, a server Duq neither reaches nor runs or one with no name, `<title> did not connect:
<cause>` for a server whose tools cannot be read, and `<title> asks for a sign-in over a transport Duq cannot sign in
over.` for a 401 over `sse`. A name kept at another address after the card SHALL be refused with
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
