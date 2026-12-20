## MODIFIED Requirements

### Requirement: A server's key goes past the model into the store of secrets

For a server that declares a required header whose value is empty or holds a placeholder, marked secret or not,
connecting SHALL stop, and Duq SHALL ask the owner with a message of its own:
`<title> needs a key: <the header's description> Answer this message with the key.`. The owner's answer to that
message SHALL be kept under `connector/<name>` and finish the connection.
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
- **THEN** the secret `connector/srv` holds `Authorization` equal to `Bearer abc`, the tools are read with it, and
  the owner is sent the text of the connection
- **AND** the journal holds no input of the message

#### Scenario: Pipeline: A key nobody asked for is refused
- **WHEN** the owner answers a message that asked nothing with `abc`, and sends `/key srv abc`
- **THEN** each is an ordinary input of the journal that reaches the model, and no secret is kept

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

### Requirement: The same actions are commands of the core for debugging

`/connect` and `/connectors` of the owner SHALL be answered by the core itself with the text of the action,
at once and without a card, and SHALL NOT be appended to the journal: `/connect` searches or connects,
`/connectors` lists, refreshes, removes or sets states. A form the command does not know SHALL be answered with its
usage. A stranger's command SHALL get the stranger's reply.

#### Scenario: The commands show and change the connections
- **GIVEN** the production installation with `context7` connected
- **WHEN** the owner sends `/connectors`, then `/connectors context7 off`, then `/connectors`
- **THEN** the first answer lists the tools of `context7` with their states, and the last lists them all as `off`

#### Scenario: Pipeline: The commands map to the actions
- **WHEN** the owner sends `/connect`, `/connect some words`, `/connect https://example.org/mcp`,
  `/connectors refresh a`, `/connectors remove a` and `/connectors a x free`
- **THEN** the search with an empty query, the search of `some words`, the connection of the address, the refresh,
  the removal and the setting of `x` to `free` are called, and the owner is sent the text of each

#### Scenario: Pipeline: The connector commands leave the journal as it was
- **WHEN** the owner sends `/connect` and `/connectors`
- **THEN** the journal holds no `input.received` of them

#### Scenario: Pipeline: An unknown form gets the usage
- **WHEN** the owner sends `/connectors a b c d`
- **THEN** the owner is sent the usage of `/connectors`, one line per form

#### Scenario: Pipeline: A stranger connects nothing
- **WHEN** a stranger sends `/connect https://example.org/mcp`
- **THEN** the stranger is sent the stranger's reply, and no action is called
