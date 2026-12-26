## MODIFIED Requirements

### Requirement: Duq greets its owner on a new version
At start, the core SHALL append an `input.received` of kind `version` (`origin` `version:<version>`) carrying the core startup signal `[startup: version <version>]` and the notes since the last greeted version; starts on an already greeted version send nothing. Non-empty owner `Language` SHALL prepend `[owner language: <tag>]` on `version`, `notice`, and `trigger` turns only before any owner message, talk turn, or compacted summary exists in the conversation, without mutating `Request.System`.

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

#### Scenario: Pipeline: Greeting and notice carry the owner's stored language without changing System
- **GIVEN** an agent whose paired owner has `Language: "ru"` and an empty journal
- **WHEN** the agent starts and greets on its version, and then runs a `notice` turn
- **THEN** both model calls receive `[owner language: ru]` at the top of the turn's user message while
  `engine.Request.System` remains byte-identical to an agent whose owner has `Language: ""`

#### Scenario: Pipeline: Owner conversation history suppresses client UI language tag on later notices
- **GIVEN** an agent whose owner has client locale `Language: "en"` and has sent a Russian message in the conversation
- **WHEN** a subsequent `notice` turn runs
- **THEN** the `notice` model call omits `[owner language: en]` so the model follows the Russian conversation history while `engine.Request.System` remains byte-identical
