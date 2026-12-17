## ADDED Requirements

### Requirement: Duq greets its owner on a new version
At every start the core SHALL put into the inbox an input of the owner with the origin `version:<version>` of
`internal/version/VERSION`, whose text asks the model to greet the owner and name that version. The owner SHALL receive
the model's answer, and no fixed greeting text. A start whose version the journal already holds SHALL send nothing.

#### Scenario: Duq greets its owner when it comes up on a new version
- **GIVEN** the production installation, whose journal holds no input with the origin `version:0.1.0.0`
- **WHEN** the pipeline deploys the commit whose `internal/version/VERSION` holds `0.1.0.0`
- **THEN** the owner receives in Telegram one message, written by the model, that names the version `0.1.0.0`
- **AND** the journal holds one `input.received` with the origin `version:0.1.0.0` and the channel `telegram`, followed
  by the `turn.started`, `model.replied`, `turn.finished` and `answer.delivered` of its turn

#### Scenario: A restart on the same version sends nothing
- **GIVEN** the production installation that has greeted its owner on its version
- **WHEN** the core's container is restarted
- **THEN** the owner receives nothing, and the journal still holds one `input.received` with the origin of that version

#### Scenario: A new installation greets its owner on its version
- **GIVEN** an empty install directory
- **WHEN** the install command of `README.md` installs the release `0.1.0.0` and the owner pairs
- **THEN** the owner receives in Telegram one message, written by the model, that names the version `0.1.0.0`, and no
  `Duq is installed and ready. Write to me here.`

#### Scenario: Pipeline: The start puts the input of its version
- **GIVEN** an agent of the version `1.2.3.4` whose owner is known in the channel `telegram` at the address `77`, with
  the default channel `telegram`
- **WHEN** it starts
- **THEN** the inbox holds one input with the origin `version:1.2.3.4`, the channel `telegram`, the address `77`, the
  owner's identifier as the user, and a text that holds `1.2.3.4`

#### Scenario: Pipeline: A second start on the same version appends nothing
- **GIVEN** an agent of the version `1.2.3.4` whose journal holds the `input.received` with the origin
  `version:1.2.3.4`
- **WHEN** it starts again and consumes its inbox
- **THEN** the journal holds one `input.received` with that origin

### Requirement: The greeting goes to the default channel
The input of the version SHALL name the owner's default channel and the address of the owner's account in it. A start
whose owner has no account in the default channel SHALL fail with `the owner has no account in the default channel
<name>`; a start whose owner's default channel is not one the core runs SHALL fail with `the default channel <name> is
not run by the core`. Neither SHALL put an input.

#### Scenario: Pipeline: The input names the default channel among the owner's accounts
- **GIVEN** an agent with the channel `telegram`, whose owner has accounts in `other` and in `telegram` and the default
  channel `telegram`
- **WHEN** it starts
- **THEN** the input of the version names the channel `telegram` and the address of the owner's account in `telegram`

#### Scenario: Pipeline: A default channel without an account stops the start
- **GIVEN** an agent whose owner has the default channel `other` and an account in `telegram` only
- **WHEN** it starts
- **THEN** the start fails with `the owner has no account in the default channel other`, and the inbox holds nothing

#### Scenario: Pipeline: A default channel the core does not run stops the start
- **GIVEN** an agent with the channel `telegram` only, whose owner has accounts in `other` and `telegram` and the
  default channel `other`
- **WHEN** it starts
- **THEN** the start fails with `the default channel other is not run by the core`, and the inbox holds nothing

### Requirement: A failed greeting is a failed turn
A model call of the greeting that fails SHALL finish its turn with the error, and the owner SHALL receive
`Turn failed: <error>` in the default channel, as for any turn. No other text SHALL be sent in its place, the greeting
SHALL NOT be tried again, and a later start on the same version SHALL send nothing.

#### Scenario: A signed-out engine fails the greeting visibly
- **GIVEN** a core on the production server whose engine is signed out, and whose journal holds no input with the
  origin of its version
- **WHEN** the core starts
- **THEN** the owner receives `Turn failed: the engine is signed out; run the install command on the server again.`
  and nothing else
- **AND** after the core's container is restarted the owner receives nothing more

### Requirement: Old greeting events are read
A journal that holds `owner.greeted` events, written by earlier versions, SHALL be read without an error; the events
SHALL change nothing.

#### Scenario: Pipeline: A journal with owner.greeted starts
- **GIVEN** a journal that holds an `owner.greeted` with the data `{"channel": "telegram"}`
- **WHEN** the agent starts
- **THEN** the start succeeds and puts the input of its version
