## MODIFIED Requirements

### Requirement: A server's key goes past the model into the store of secrets

For a server that declares a required header whose value is empty or holds a placeholder, marked secret or not,
connecting SHALL stop, and Duq SHALL ask the owner with a message of its own:
`<title> needs a key: <the header's description> Answer this message with the key.`. The owner's answer to that
message SHALL be kept under `connector/<name>` and finish the connection, and Duq SHALL remove it from the chat.
The key SHALL NOT reach the journal, the model or the table `connectors`.

#### Scenario: A server with a key is connected
- **WHEN** the owner asks Duq in words to connect a server of the registry that declares a required header with a
  placeholder, approves the card, and answers the message Duq asked the key with
- **THEN** Duq answers that the server is connected and names its tools, and the owner typed no command
- **AND** the journal holds no event with the key

#### Scenario: Pipeline: The key fills the declared value
- **GIVEN** a waiting connector `srv` whose required header `Authorization` declares the value
  `Bearer {token}`, asked with the message `q1`
- **WHEN** the owner answers `q1` with `abc`
- **THEN** the secret `connector/srv` holds `Authorization` equal to `Bearer abc`, the tools are read with it, the
  owner's message is removed, and the owner is sent the text of the connection
- **AND** the journal holds no input of the message

#### Scenario: Pipeline: A key nobody asked for is refused
- **WHEN** the owner sends `/key nothing abc`, and answers a message that asked nothing with `abc`
- **THEN** the owner is sent `Nothing asks for a key.` for the command, the answer is an ordinary input of the
  journal, and no secret is kept

#### Scenario: Pipeline: A required header not marked secret is asked for too
- **GIVEN** a server whose required header `Authorization`, not marked secret, declares the value `Bearer {api_key}`
- **WHEN** it is connected
- **THEN** the owner is asked `<title> needs a key: <description> Answer this message with the key.`, the text the
  caller receives ends with `the owner answers Duq's message with the key.`, and the server is asked nothing

#### Scenario: Pipeline: A server that needs two values asks twice
- **GIVEN** a server with the required headers `A` and `B` without values
- **WHEN** it is connected, and the owner answers each question
- **THEN** the first question names `A`, the second `B`, and after the second answer the text is the connection's

#### Scenario: Pipeline: A question outlives a restart
- **GIVEN** a connector kept with the question `q1`
- **WHEN** the manager is made anew over the same stores, and the owner answers `q1`
- **THEN** the key is kept and the connection goes on
