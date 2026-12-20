## MODIFIED Requirements

### Requirement: Duq signs in to a server that asks for OAuth

When a server answers 401 at its connection, the outcome of connecting SHALL be `waits for a sign-in` with the
link; outside the client the owner SHALL be sent `<title> asks for a sign-in.` with the button of the client.
The link SHALL be the authorization address of the MCP authorization specification, for the client `<public address>/oauth/client.json` or one registered dynamically.
After the owner signs in, Duq SHALL finish the connection and tell the owner its text in the default channel.

#### Scenario: The owner signs in to a server from the chat
- **GIVEN** the production installation with its public address
- **WHEN** the owner asks Duq to connect an MCP server that asks for OAuth, approves the card, presses the button Duq
  sends, presses `Sign in` in the client, and signs in in the browser
- **THEN** the browser shows `Signed in. Return to the chat with Duq.`
- **AND** Duq tells the owner in Telegram that the server is connected and names its tools

#### Scenario: A tool of a signed-in server answers
- **GIVEN** a server the owner signed in to
- **WHEN** the owner asks Duq something that server's tool answers, and approves the card
- **THEN** the answer holds what the server returned

#### Scenario: Pipeline: The link carries what the specification asks
- **GIVEN** a server that answers 401 with its resource metadata, and an authorization server that supports Client
  ID Metadata Documents
- **WHEN** the server is connected
- **THEN** the outcome is `waits for a sign-in`, and its link has `client_id` equal to
  `<public address>/oauth/client.json`, `redirect_uri` equal to `<public address>/oauth/callback`,
  `code_challenge_method` `S256`, `resource` equal to the server's address, and a `state`

#### Scenario: Pipeline: The callback finishes the connection
- **GIVEN** a sign-in under way
- **WHEN** `GET /oauth/callback` is called with its `state` and a code the authorization server accepts
- **THEN** the answer is 200 `Signed in. Return to the chat with Duq.`
- **AND** the connector is connected with the server's tools, and the owner is sent the text of the connection

#### Scenario: Pipeline: A server without a Client ID Metadata Document registers Duq
- **GIVEN** an authorization server that supports dynamic registration only
- **WHEN** the server is connected
- **THEN** the authorization server receives a registration with `client_name` `Duq` and the redirect address
  `<public address>/oauth/callback`, and the link carries the `client_id` it returned

#### Scenario: Pipeline: A second request gets the same link
- **GIVEN** a sign-in under way for the connector `srv`
- **WHEN** `srv` is connected again
- **THEN** the outcome carries the same link, and the authorization server is asked nothing

#### Scenario: Pipeline: A server that cannot be signed in to says why
- **GIVEN** a server that answers 401 and has no resource metadata
- **WHEN** it is connected
- **THEN** the text begins with `<title> did not sign in: `, and no connector is kept

## REMOVED Requirements

### Requirement: Without a public address a sign-in is not started
**Reason**: Every installation has a public address.
**Migration**: The installer asks the address of an installation that has none.
