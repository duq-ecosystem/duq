## MODIFIED Requirements

### Requirement: A server's key goes past the model into the store of secrets

For a server that declares a required header whose value is empty or holds a placeholder, connecting SHALL stop,
and the owner SHALL be shown where to give the key in the client. `GiveKey` of the client interface and the
debugging command `/key` SHALL keep the header's value under `connector/<name>` and finish the connection. The key
SHALL NOT reach the journal, the model or the table `connectors`.

#### Scenario: A server with a key is connected
- **WHEN** the owner asks Duq to connect a server of the registry that declares a required header with a placeholder, approves
  the card, presses the button Duq sends, and gives the key in the client
- **THEN** the core answers that the server is connected and names its tools
- **AND** the journal holds no event with the key

#### Scenario: Pipeline: The key fills the declared value
- **GIVEN** a waiting connector `srv` whose required header `Authorization` declares the value
  `Bearer {token}`
- **WHEN** the owner sends `/key srv abc`
- **THEN** the secret `connector/srv` holds `Authorization` equal to `Bearer abc`, the tools are read with it, and
  the owner is sent the text of the connection
- **AND** the journal holds no input of the message

#### Scenario: Pipeline: A key nobody asked for is refused
- **WHEN** the owner sends `/key nothing abc`
- **THEN** the owner is sent `Nothing asks for a key.`, and no secret is kept

#### Scenario: Pipeline: A required header not marked secret is asked for too
- **GIVEN** a server whose required header `Authorization`, not marked secret, declares the value `Bearer {api_key}`
- **WHEN** it is connected
- **THEN** the owner is sent `<title> needs a key: <description>` with the button of the client, and the server is
  asked nothing
