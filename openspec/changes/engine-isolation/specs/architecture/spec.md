## MODIFIED Requirements

### Requirement: Production runs the target architecture
After the deployment of this change the production server SHALL answer the owner by the engine the core calls: the
model provider for an engine without a runtime, and the runtime in the container of the service `engine` for an
engine with one, signed in with `duq login`.

#### Scenario: Pipeline: production answers through the core's engine
- **GIVEN** the deployment job of the change's last commit is green and the engine is signed in
- **WHEN** the owner writes `Reply with the single word: pong` to the bot in Telegram
- **THEN** the owner's chat receives a message whose text contains `pong`
- **AND** the production journal holds that turn's five events, the last one `answer.delivered`
- **AND** after the owner writes `What is your name? Answer in one word.`, the chat receives a message whose text
  contains `Duq`
- **AND** after the core's container is restarted and the owner writes
  `Which single word did I ask you to reply with?`, the chat receives a message whose text contains `pong`

### Requirement: What a sign-in obtains is kept in the database
A key that the sign-in of an engine without a runtime hands to Duq SHALL be kept sealed in the table `secrets` of
the core's database, under `engine/<adapter name>`, and nowhere else: not in a file and not in `.env`. What the
sign-in of an engine with a runtime obtains is the runtime's own and SHALL be kept in the engine's directory.

#### Scenario: Sign-in survives a new engine directory
- **GIVEN** the engine `native`, signed in
- **WHEN** the engine's directory is emptied and `duq login --status` runs
- **THEN** it exits with 0

#### Scenario: Login without a database fails
- **GIVEN** the engine `native`, and a database address nothing listens at
- **WHEN** `duq login` runs
- **THEN** it exits with a non-zero status and its error names `DUQ_POSTGRES_DSN`
