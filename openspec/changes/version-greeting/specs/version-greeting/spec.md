## ADDED Requirements

### Requirement: Duq greets its owner on a new version
Once the core has started with its engine signed in, or its engine has been signed in, the core SHALL put into the
inbox an input of the owner with the origin `version:<version>` of `internal/version/VERSION`, whose text asks the model
to greet the owner, name that version and tell what the owner can do now. The owner SHALL receive the model's answer,
and no fixed greeting text. A start whose version the journal already holds SHALL send nothing.

#### Scenario: Duq greets its owner when it comes up on a new version
- **GIVEN** the production installation, whose journal holds no input with the origin `version:0.1.0.0`
- **WHEN** the pipeline deploys the commit whose `internal/version/VERSION` holds `0.1.0.0`
- **THEN** the owner receives in Telegram one message, written by the model, that names the version `0.1.0.0` and
  tells, in the owner's language and in words for the owner, what `internal/version/notes/0.1.0.0.md` says
- **AND** the journal holds one `input.received` with the origin `version:0.1.0.0` and the channel `telegram`, followed
  by the `turn.started`, `model.replied`, `turn.finished` and `answer.delivered` of its turn

#### Scenario: A restart on the same version sends nothing
- **GIVEN** the production installation that has greeted its owner on its version
- **WHEN** the core's container is restarted
- **THEN** the owner receives nothing, and the journal still holds one `input.received` with the origin of that version

#### Scenario: A new installation greets its owner on its version
- **GIVEN** an empty install directory
- **WHEN** the install command of `README.md` installs the release `0.1.0.0`, the owner pairs and signs the engine in
- **THEN** after `Signed in.` the owner receives in Telegram one message, written by the model, that names the version
  `0.1.0.0` and tells what its notes say, and no `Duq is installed and ready. Write to me here.`

#### Scenario: Pipeline: The start puts the input of its version
- **GIVEN** an agent of the version `1.2.3.4` with the notes `Reads voice messages.` of `1.2.3.4`, whose owner is known
  in the default channel `telegram` at the address `77` and whose engine is signed in
- **WHEN** it starts
- **THEN** the inbox holds one input with the origin `version:1.2.3.4`, the channel `telegram`, the address `77`, the
  owner's identifier as the user, and a text that holds `1.2.3.4` and `Reads voice messages.`

#### Scenario: Pipeline: A second start on the same version appends nothing
- **GIVEN** an agent of the version `1.2.3.4` whose journal holds the `input.received` with the origin
  `version:1.2.3.4`
- **WHEN** it starts again and consumes its inbox
- **THEN** the journal holds one `input.received` with that origin

### Requirement: The greeting tells what came since the last greeted version
The text of the input of the version SHALL hold the notes of every version after the last version greeted, up to and
including the current one, oldest first, each under its version. The last version greeted SHALL be the version of the
latest `input.received` with an origin `version:<version>` in the journal. When the journal holds no such input, or no
version with notes lies after it up to the current one, the text SHALL hold the notes of the current version alone.

#### Scenario: Pipeline: Versions jumped over are told oldest first
- **GIVEN** an agent of the version `1.2.0.0` with notes of `1.0.0.0`, `1.1.0.0` and `1.2.0.0`, whose journal holds
  the `input.received` with the origin `version:1.0.0.0`
- **WHEN** it starts
- **THEN** the text of the input of the version holds the notes of `1.1.0.0` and then those of `1.2.0.0`, each under
  its version, and not the notes of `1.0.0.0`

#### Scenario: Pipeline: A journal without a greeted version gets the current notes
- **GIVEN** an agent of the version `1.2.0.0` with notes of `1.1.0.0` and `1.2.0.0`, whose journal holds no input with
  an origin `version:*`
- **WHEN** it starts
- **THEN** the text of the input of the version holds the notes of `1.2.0.0` and not those of `1.1.0.0`

#### Scenario: Pipeline: An older version gets its own notes
- **GIVEN** an agent of the version `1.1.0.0` with notes of `1.1.0.0` and `1.2.0.0`, whose journal holds the
  `input.received` with the origin `version:1.2.0.0`
- **WHEN** it starts
- **THEN** the text of the input of the version holds the notes of `1.1.0.0` and not those of `1.2.0.0`

### Requirement: Every version has its notes
Every version SHALL have one file of notes, `internal/version/notes/<version>.md`, that tells a user what the version
brought. The programs SHALL carry the notes of every version. A version without its notes, or a file of notes not
named by a version, SHALL fail the pipeline before anything is published.

#### Scenario: Pipeline: A version without notes fails the pipeline
- **WHEN** a pull request writes `0.2.0.0` into `internal/version/VERSION` and adds no
  `internal/version/notes/0.2.0.0.md`
- **THEN** the step `Tests` of its pipeline fails, naming `internal/version/notes/0.2.0.0.md`

### Requirement: The greeting goes to the default channel
The input of the version SHALL name the default channel `DUQ_DEFAULT_CHANNEL` and the address of the owner's account
in it. A greeting whose owner has no account in the default channel SHALL stop the core with `the owner has no account
in the default channel <name>`; a greeting whose default channel is not one the core runs SHALL stop the core with
`the default channel <name> is not run by the core`. Neither SHALL put an input.

#### Scenario: Pipeline: The input names the default channel among the owner's accounts
- **GIVEN** an agent with the channel `telegram` as its default channel, whose owner has accounts in `other` and in
  `telegram`
- **WHEN** it starts
- **THEN** the input of the version names the channel `telegram` and the address of the owner's account in `telegram`

#### Scenario: Pipeline: A default channel without an account stops the start
- **GIVEN** an agent with the default channel `other`, whose owner has an account in `telegram` only
- **WHEN** it starts
- **THEN** the start fails with `the owner has no account in the default channel other`, and the inbox holds nothing

#### Scenario: Pipeline: A default channel the core does not run stops the start
- **GIVEN** an agent with the channel `telegram` only and the default channel `other`, whose owner has accounts in
  `other` and `telegram`
- **WHEN** it starts
- **THEN** the start fails with `the default channel other is not run by the core`, and the inbox holds nothing

### Requirement: A failed greeting is a failed turn
A model call of the greeting that fails SHALL finish its turn with the error, and the owner SHALL receive
`Turn failed: <error>` in the default channel, as for any turn. No other text SHALL be sent in its place, the greeting
SHALL NOT be tried again, and a later start on the same version SHALL send nothing.

#### Scenario: A failed greeting is not tried again
- **GIVEN** a core on the production server whose stored sign-in the model runtime no longer accepts, and whose
  journal holds no input with the origin of its version
- **WHEN** the core starts
- **THEN** the owner receives `Turn failed: the engine is signed out.` and the sign-in of `channel-setup`
- **AND** after `Signed in.` the owner receives no greeting, and after the core's container is restarted nothing more

### Requirement: Old greeting events are read
A journal that holds `owner.greeted` events, written by earlier versions, SHALL be read without an error; the events
SHALL change nothing.

#### Scenario: Pipeline: A journal with owner.greeted starts
- **GIVEN** a journal that holds an `owner.greeted` with the data `{"channel": "telegram"}`
- **WHEN** the agent starts
- **THEN** the start succeeds and puts the input of its version
