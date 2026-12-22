## MODIFIED Requirements

### Requirement: A server's key is asked of the owner

For a server that declares a required header whose value is empty or holds one `{placeholder}`, marked secret or
not, connecting SHALL keep the connector, ask the server nothing, send the owner `<title> needs a key: <the
header's description>` with the client's button, and answer `<title> needs a key. Duq showed the owner where to
give it.`. Several such headers SHALL be asked for in turn. `/key` for a connector that waits for no key SHALL be answered `Nothing asks for a key.`.

#### Scenario: Pipeline: A server of the registry that needs a key waits for it
- **GIVEN** a registry entry whose required header `Authorization`, not marked secret, declares `Bearer {api_key}`
- **WHEN** it is connected
- **THEN** the text is `<title> needs a key. Duq showed the owner where to give it.`, the owner is sent
  `<title> needs a key: <description>` with the button of the client, the server is asked nothing, and
  `/connectors` shows the connector with `waits for a key`

#### Scenario: Pipeline: Every waiting header is asked for in turn
- **GIVEN** a waiting connector with the required headers `X-User` and `X-Key`, both without a value
- **WHEN** the owner sends `/key <name> u`, then `/key <name> k`
- **THEN** the first answer asks for the key of `X-Key`, and the second is the text of the connection, the tools
  read with both headers

#### Scenario: Pipeline: A key nobody asked for is refused
- **WHEN** the owner sends `/key nothing abc`
- **THEN** the owner is sent `Nothing asks for a key.`, and no secret is kept

### Requirement: The key is kept past the model

`GiveKey` of `ClientService` and the debugging command `/key <name> <key>` SHALL keep, in the secret
`connector/<name>`, the header's value — the key, or the declared value with its placeholder replaced by the key —
and finish the connection. The key SHALL NOT reach the journal, the model or the table `connectors`. A connection
that fails after the key SHALL keep neither the connector nor the secret.

#### Scenario: A server with a key is connected
- **WHEN** the owner asks Duq to connect a server of the registry that declares a required header with a
  placeholder, approves the card, presses the button Duq sends, and gives the key in the client
- **THEN** the client shows the server connected with its tools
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
