## MODIFIED Requirements

### Requirement: Duq greets its owner on a new version
Once the core has started, the core SHALL append to the journal an input of the kind `version` with the origin
`version:<version>` of `internal/version/VERSION`, whose text asks the model to greet the owner, name that version and
tell what the owner can do now. The owner SHALL receive the model's answer, and no fixed greeting text. A start whose version the journal already holds SHALL send nothing.

#### Scenario: Duq greets its owner when it comes up on a new version
- **GIVEN** the production installation, whose journal holds no input with the origin `version:0.0.0.0`
- **WHEN** the pipeline deploys the commit whose `internal/version/VERSION` holds `0.0.0.0`
- **THEN** the owner receives in Telegram one message, written by the model, that names the version `0.0.0.0` and
  tells, in the owner's language and in words for the owner, what `internal/version/notes/0.0.0.0.md` says
- **AND** the journal holds one `input.received` with the origin `version:0.0.0.0` and the channel `telegram`, followed
  by the `turn.started`, `model.replied`, `turn.finished` and `answer.delivered` of its turn

#### Scenario: A restart on the same version sends nothing
- **GIVEN** the production installation that has greeted its owner on its version
- **WHEN** the core's container is restarted
- **THEN** the owner receives nothing, and the journal still holds one `input.received` with the origin of that version

#### Scenario: A new installation greets its owner on its version
- **GIVEN** an empty install directory
- **WHEN** the install command of `README.md` installs the release `0.0.0.0`, the owner pairs and signs the engine in
  on the installer's terminal
- **THEN** after `Duq is installed.` the owner receives in Telegram one message, written by the model, that names the version
  `0.0.0.0` and tells what its notes say, and no `Duq is installed and ready. Write to me here.`

#### Scenario: Pipeline: The start puts the input of its version
- **GIVEN** an agent of the version `1.2.3.4` with the notes `Reads voice messages.` of `1.2.3.4`, whose owner is known
  in the default channel `telegram` at the address `77` and whose engine is signed in
- **WHEN** it starts
- **THEN** the journal holds one `input.received` of the kind `version` with the origin `version:1.2.3.4`, the channel `telegram`, the address `77`, the
  owner's identifier as the user, and a text that holds `1.2.3.4` and `Reads voice messages.`

#### Scenario: Pipeline: A second start on the same version appends nothing
- **GIVEN** an agent of the version `1.2.3.4` whose journal holds the `input.received` with the origin
  `version:1.2.3.4`
- **WHEN** it starts again
- **THEN** the journal holds one `input.received` with that origin

### Requirement: The greeting goes to the default channel
The input of the version SHALL name the default channel `DUQ_DEFAULT_CHANNEL` and the address of the owner's account
in it. A greeting whose owner has no account in the default channel SHALL stop the core with `the owner has no account
in the default channel <name>` and SHALL put no input.

#### Scenario: Pipeline: The input names the default channel among the owner's accounts
- **GIVEN** an agent with the channel `telegram` as its default channel, whose owner has accounts in `other` and in
  `telegram`
- **WHEN** it starts
- **THEN** the input of the version names the channel `telegram` and the address of the owner's account in `telegram`

#### Scenario: Pipeline: A default channel without an account stops the start
- **GIVEN** an agent with the default channel `other`, whose owner has an account in `telegram` only
- **WHEN** it starts
- **THEN** the start fails with `the owner has no account in the default channel other`, and the journal holds nothing
