## MODIFIED Requirements

### Requirement: Duq signs in to a server that asks for OAuth

When a server answers 401 at its connection, Duq SHALL ask the owner with a message of its own that holds the
authorization address of the MCP authorization specification, for a client registered dynamically with the return
address `DUQ_CONNECTORS_SIGNIN_REDIRECT`, and says to answer it with the address the browser ends at. The owner's
answer SHALL finish the connection past the model and the journal.

#### Scenario: The owner signs in to a server from the chat
- **GIVEN** the production installation, which has no public address
- **WHEN** the owner asks Duq to connect an MCP server that asks for OAuth, approves the card, opens the link of
  Duq's question, allows the access, and answers the question with the address of the page the browser ended at
- **THEN** Duq tells the owner in Telegram that the server is connected and names its tools
- **AND** the journal holds no event with that address

#### Scenario: A tool of a signed-in server answers
- **GIVEN** a server the owner signed in to
- **WHEN** the owner asks Duq something that server's tool answers, and approves the card
- **THEN** the answer holds what the server returned

#### Scenario: Pipeline: The link carries what the specification asks
- **GIVEN** a server that answers 401 with its resource metadata, and an authorization server that registers
  clients dynamically
- **WHEN** the server is connected
- **THEN** the owner is asked a question that begins with `<title> asks for a sign-in. Open: <URL>`, and the URL
  has the `client_id` the registration returned, `redirect_uri` equal to `DUQ_CONNECTORS_SIGNIN_REDIRECT`,
  `code_challenge_method` `S256`, `resource` equal to the server's address, and a `state`
- **AND** the caller receives `<title> asks for a sign-in. Duq sent the owner the link; the owner answers Duq's
  message with the address the browser ends at.`

#### Scenario: Pipeline: The callback finishes the connection
- **GIVEN** a sign-in under way, asked with the message `q1`
- **WHEN** the owner answers `q1` with the return address carrying the sign-in's `state` and a code the
  authorization server accepts
- **THEN** the connector is connected with the server's tools, the owner is sent the text of the connection, and
  the journal holds no input of the answer

#### Scenario: Pipeline: A server without a Client ID Metadata Document registers Duq
- **GIVEN** an authorization server that registers clients dynamically
- **WHEN** the server is connected
- **THEN** the authorization server receives a registration with `client_name` `Duq` and the redirect address
  `DUQ_CONNECTORS_SIGNIN_REDIRECT`

#### Scenario: Pipeline: A second request gets the same link
- **GIVEN** a sign-in under way for the connector `srv`
- **WHEN** `srv` is connected again
- **THEN** the caller receives the same text, the owner is asked nothing, and the authorization server is asked
  nothing

#### Scenario: Pipeline: A server that cannot be signed in to says why
- **GIVEN** a server that answers 401 and has no resource metadata, and one whose authorization server registers no
  client dynamically
- **WHEN** each is connected
- **THEN** the text begins with `<title> did not sign in: `, and no connector is kept

### Requirement: A sign-in link is good for a bounded time

A sign-in under way SHALL end `DUQ_CONNECTORS_SIGNIN_TIMEOUT` seconds after it started, and when the core stops.
An answer SHALL act on a sign-in once, only while it is under way, and only with its `state`.

#### Scenario: Pipeline: A sign-in nobody finished is told
- **GIVEN** a sign-in under way at a connection
- **WHEN** `DUQ_CONNECTORS_SIGNIN_TIMEOUT` seconds pass without an answer
- **THEN** the owner is sent
  `<title> was not signed in to: the link is no longer good. Ask Duq to connect it again.`
- **AND** the connector is kept, not connected, and `/connectors` shows it with `waits for a sign-in`

#### Scenario: Pipeline: An unknown state is refused
- **GIVEN** a sign-in under way, asked with the message `q1`
- **WHEN** the owner answers `q1` with a return address of another `state`, and answers a question of a sign-in
  that ended
- **THEN** the first answer is `That address is of another sign-in. Ask Duq to connect the server again.`, and the
  second is an ordinary input of the journal

#### Scenario: Pipeline: A refusal of the service is told
- **GIVEN** a sign-in under way at a connection
- **WHEN** the owner answers its question with the return address carrying its `state` and `error=access_denied`
- **THEN** the owner is sent `<title> did not sign in: the service refused: access_denied`

#### Scenario: Pipeline: An answer that is no address is asked for again
- **GIVEN** a sign-in under way, asked with the message `q1`
- **WHEN** the owner answers `q1` with `done`, then with the return address
- **THEN** the first answer is `That is not the address of the page. Copy it whole from the browser's address bar
  and answer the message again.`, and the second finishes the connection

## REMOVED Requirements

### Requirement: The core serves the public address on a port of its own
**Reason**: Duq has no public address; the sign-in returns by the owner's answer.
**Migration**: None; the variables `DUQ_PUBLIC_URL` and `DUQ_PUBLIC_ADDR` are dropped.

### Requirement: Without a public address a sign-in is not started
**Reason**: A sign-in needs no public address.
**Migration**: None.

## ADDED Requirements

### Requirement: The return address of a sign-in is on the loopback

The core SHALL NOT start with a `DUQ_CONNECTORS_SIGNIN_REDIRECT` that is not an `http` address of `127.0.0.1` or
`localhost`, and SHALL listen for nothing at it.

#### Scenario: Pipeline: A return address off the loopback stops the core
- **WHEN** the core is started with `DUQ_CONNECTORS_SIGNIN_REDIRECT` equal to `https://duq.example/oauth/callback`
- **THEN** the start fails and names `DUQ_CONNECTORS_SIGNIN_REDIRECT`

#### Scenario: Nothing of Duq is reachable from outside
- **GIVEN** the production installation after the deployment
- **WHEN** the listening ports of the stack are listed on the server
- **THEN** none is published beyond `127.0.0.1`, and the stack has no service `edge`
