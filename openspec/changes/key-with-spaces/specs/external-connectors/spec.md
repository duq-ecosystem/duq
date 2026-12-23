## MODIFIED Requirements

### Requirement: The same actions are commands of the core, kept as inputs

`/connect`, `/connectors` and `/key` of the owner SHALL be answered by the core itself with the text of the action,
without a card, and SHALL be appended to the journal as inputs of the kind `command`. `/connect` with one word that
holds a slash or names a shipped server connects it, and searches any other words; `/connectors` lists, removes or
sets states. An unknown form SHALL be answered with its usage, a stranger with the stranger's reply.

#### Scenario: The commands show and change the connections
- **GIVEN** the production installation with `context7` connected
- **WHEN** the owner sends `/connectors`, then `/connectors context7 off`, then `/connectors`
- **THEN** the first answer lists the tools of `context7` with their states, and the last lists them all as `off`

#### Scenario: Pipeline: The commands map to the actions
- **WHEN** the owner sends `/connect`, `/connect some words`, `/connect https://example.org/mcp`,
  `/connectors remove a`, `/connectors a free` and `/connectors a x free`
- **THEN** the search with an empty query, the search of `some words`, the connection of the address, the removal,
  the setting of every tool of `a` to `free` and the setting of `x` to `free` are called, and the owner is sent the
  text of each

#### Scenario: Pipeline: An unknown form gets the usage
- **WHEN** the owner sends `/connectors a b c d`, `/key` and `/key a`
- **THEN** the owner is sent the usage of `/connectors`, one line per form, none of which reads a server again,
  and twice the usage of `/key`, and the journal is given no word of the two calls of `/key`

#### Scenario: Pipeline: A stranger connects nothing
- **WHEN** a stranger sends `/connect https://example.org/mcp`
- **THEN** the stranger is sent the stranger's reply, and no action is called

#### Scenario: Pipeline: The connector commands are inputs of their kind
- **WHEN** the owner sends `/connect`, `/connectors` and `/key a b`
- **THEN** the journal holds three `input.received` of the kind `command` and none of the kind `message` of them,
  and no event holds `b`

### Requirement: The key is kept past the model

`/key <name> <key>` SHALL offer `command.Keeper`; its key is every word after the name, one space between. Its
`Keep` SHALL keep, in the secret `connector/<name>`, the value of the first waiting header, and give the journal
the name and the connector's identity; with nothing waiting, the name alone; else no word. Its run SHALL finish
that connection. The key SHALL NOT reach the journal, the model or the table `connectors`. Only a server's refusal
after it SHALL drop connector and secret.

#### Scenario: A server with a key is connected
- **WHEN** the owner asks Duq to connect a server of the registry that declares a required header with a placeholder, approves
  the card, and sends the `/key <name> <key>` Duq asked for
- **THEN** the core answers that the server is connected and names its tools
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
