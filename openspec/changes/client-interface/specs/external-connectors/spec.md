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
`GiveKey` of `ClientService` and `/key <name> <key>`, which SHALL offer `command.Keeper` and whose key is every word
after the name, SHALL keep the value of the first waiting header in the secret of the connector and finish the
connection. The journal SHALL be given the name and the connector's identity; with nothing waiting, the name; else no
word. The key SHALL NOT reach the journal, the model or `connectors`. Only a server's refusal after it SHALL drop
connector and secret.

#### Scenario: A server with a key is connected
- **WHEN** the owner asks Duq to connect a server of the registry that declares a required header with a
  placeholder, approves the card, presses the button Duq sends, and gives the key in the client
- **THEN** the client shows the server connected with its tools
- **AND** the journal holds no event with the key

#### Scenario: A key with a space is given
- **GIVEN** a server kept on the production installation that waits for a key
- **WHEN** the owner sends `/key <name> <word> <word>`
- **THEN** Duq answers with the text of the connection, or with the server's own refusal of the key, and not with
  the usage of `/key`
- **AND** the journal holds no event with either word

#### Scenario: Pipeline: The key fills the declared value
- **GIVEN** a waiting connector `srv` whose required header `Authorization` declares the value
  `Bearer {token}`
- **WHEN** the owner sends `/key srv abc`
- **THEN** the secret `connector/srv` holds `Authorization` equal to `Bearer abc`, the tools are read with it, and
  the owner is sent the text of the connection
- **AND** the words the journal is given are `srv` and the identity of the connector, and not `abc`

#### Scenario: Pipeline: A key of several words is kept whole
- **GIVEN** a waiting connector `srv` whose required header `Authorization` has no value
- **WHEN** the owner sends `/key srv Bearer abc def`
- **THEN** the secret `connector/srv` holds `Authorization` equal to `Bearer abc def`, the owner is sent the text of
  the connection, and the words the journal is given are `srv` and the identity of the connector

#### Scenario: Pipeline: The key is kept when the message is handed over
- **GIVEN** a waiting connector `srv` whose required header `Authorization` has no value
- **WHEN** `Keep` of the command `key` is called with `srv` and `abc`, and `Run` is not called
- **THEN** the secret `connector/srv` holds `Authorization` equal to `abc`, the server was asked nothing, and
  `Keep` returned `srv` and the identity of the connector

#### Scenario: Pipeline: A key nothing waits for is not kept
- **GIVEN** a connected connector `srv` and no connector `other`
- **WHEN** `Keep` of the command `key` is called with `srv` and `abc`, then with `other` and `abc`, and `Run` with
  the words each returned
- **THEN** `Keep` returned `srv`, then `other`, no secret holds `abc`, and both are answered
  `Nothing asks for a key.`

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

#### Scenario: Pipeline: A key whose command is run again goes on with the connection
- **GIVEN** a waiting connector `srv` whose key was kept by `Keep`, which returned `srv` and its identity
- **WHEN** `Run` of the command `key` is called twice with those words
- **THEN** the first answers with the text of the connection, the second `<title> is already connected.`, and the
  secret `connector/srv` holds the key once, as the value of `Authorization`
