## MODIFIED Requirements

### Requirement: The engine runtime is signed in with one command
The engine's sign-in command, `duq-gateway login` for an engine without a runtime and `duq-engine login` for an
engine with one, SHALL read the engine's variables, run the sign-in of that engine with the terminal of the caller,
and exit with the code 0 when it succeeds. What the sign-in stores SHALL be what the engine later runs with. When a
variable is absent or invalid or the sign-in fails, it SHALL write one line `<program>: <error>` to standard error
and exit with code 1.

#### Scenario: Login signs the runtime in
- **GIVEN** `DUQ_ENGINE_COMMAND` naming the engine's runtime and an empty `DUQ_ENGINE_DIR`
- **WHEN** `duq-engine login` is run and its sign-in is completed
- **THEN** it exits with code 0
- **AND** a stack started with the same variables answers the owner

#### Scenario: Login reports a missing runtime
- **GIVEN** `DUQ_ENGINE_COMMAND` naming a file that does not exist
- **WHEN** `duq-engine login` is run
- **THEN** it exits with code 1 and standard error is one line that starts with `duq-engine: ` and contains
  `DUQ_ENGINE_COMMAND`

#### Scenario: Extra argument after login
- **WHEN** `duq-engine login extra` and `duq-gateway login extra` are run
- **THEN** each exits with 1 and standard error is `<program>: unexpected argument: extra`

### Requirement: Production runs the target architecture
After the deployment of this change the production server SHALL answer the owner through the gateway: by the model
provider the gateway calls for an engine without a runtime, and by the runtime in the container of the service
`engine` for an engine with one.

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
A key or a token that the sign-in of an engine hands to Duq SHALL be kept sealed in the table `secrets` of the
database, under `engine/<adapter name>`, and nowhere else: not in a file and not in `.env`. A runtime that signs in by
itself and keeps its own sign-in files keeps them in the engine's directory.

#### Scenario: Sign-in survives a new engine directory
- **GIVEN** an engine whose sign-in hands Duq a key or a token, signed in
- **WHEN** the engine's directory is emptied and the engine's sign-in command runs with `--status`
- **THEN** it exits with 0

#### Scenario: Login without a database fails
- **GIVEN** the engine `native`, and a database address nothing listens at
- **WHEN** `duq-gateway login` runs
- **THEN** it exits with a non-zero status and its error names `DUQ_POSTGRES_DSN`
