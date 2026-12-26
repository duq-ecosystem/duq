# version-greeting Specification

## Purpose

When Duq comes up on a new version, it greets its owner in the default channel with a message the model writes itself,
naming the version and telling what came with it since the last greeted version.

## Requirements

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

### Requirement: A failed greeting is a failed turn
A model call of the greeting that fails SHALL finish its turn with the error, and the owner SHALL receive
`Turn failed: <error>` in the default channel, as for any turn. No other text SHALL be sent in its place, the greeting
SHALL NOT be tried again, and a later start on the same version SHALL send nothing.

#### Scenario: A failed greeting is not tried again
- **GIVEN** a core on the production server whose stored sign-in the model runtime no longer accepts, and whose
  journal holds no input with the origin of its version
- **WHEN** the core starts
- **THEN** the owner receives `Turn failed: the engine is signed out; run the install command on the server again.`
- **AND** after the install command has signed the engine in again the owner receives no greeting, and after the
  core's container is restarted nothing more

### Requirement: Old greeting events are read
A journal that holds `owner.greeted` events, written by earlier versions, SHALL be read without an error; the events
SHALL change nothing.

#### Scenario: Pipeline: A journal with owner.greeted starts
- **GIVEN** a journal that holds an `owner.greeted` with the data `{"channel": "telegram"}`
- **WHEN** the agent starts
- **THEN** the start succeeds and puts the input of its version

### Requirement: Every version has its file of notes
Every version SHALL have one file of notes, `internal/version/notes/<version>.md`, that tells a user what the version
brought. The programs of a release SHALL carry the notes of every version: the repository holds those of `0.0.0.0`,
and the pipeline SHALL write the others into the build from the GitHub releases. A version without its notes, or a file of notes not
named by a version, SHALL fail the pipeline before anything is published.

#### Scenario: Pipeline: A version without its notes fails the tests
- **WHEN** a pull request writes `0.2.0.0` into `internal/version/VERSION` and adds no
  `internal/version/notes/0.2.0.0.md`
- **THEN** the step `Tests` of its pipeline fails with `version 0.2.0.0 has no notes`

#### Scenario: Pipeline: A file of notes not named by a version fails the tests
- **WHEN** a pull request adds `internal/version/notes/next.md`
- **THEN** the step `Tests` of its pipeline fails with `version "next" is not major.minor.patch.fix`

### Requirement: The notes of 0.0.0.0 promise no sign-in in the chat
`internal/version/notes/0.0.0.0.md` SHALL hold no line that says the engine is signed in in the chat, since the engine
is signed in on the installer's terminal.

#### Scenario: The greeting of 0.0.0.0 does not ask for a sign-in in the chat
- **GIVEN** the production installation, whose journal holds no input with the origin `version:0.0.0.0`
- **WHEN** the pipeline deploys the commit whose `internal/version/VERSION` holds `0.0.0.0`
- **THEN** the greeting the owner receives in Telegram does not say that the engine is signed in in the chat

### Requirement: version-greeting is built of these packages
The capability SHALL be built of `internal/agent`, whose `greet.go` puts the input of the version, once `Run` runs,
with the text of the embedded `version.md`, and whose `events.go` reads the last greeted version;
`internal/version`, which holds `VERSION` and the notes, stated by its own capability; and `cmd/duq`, which gives
the application the version and its notes. `internal/agent` SHALL NOT import `internal/version`.

#### Scenario: Pipeline: The greeting is an input like any other
- **GIVEN** an agent of the version `1.2.3.4` whose owner is known in the default channel
- **WHEN** it starts and runs
- **THEN** the engine is called once with the text of the input of the version as its last message, and the answer
  is sent to the owner's address in the default channel

### Requirement: The version reaches the application as agent.Version
`cmd/duq` SHALL give the application `agent.Version`: the version's `Name`, and `Notes`, which, given the last
version greeted, SHALL return the note (a version and its text) of every version after it up to `Name`, oldest
first; with no last version, or with no version after it up to `Name`, the note of `Name` alone. An error
of `Notes` SHALL stop the core.

#### Scenario: Pipeline: Notes that cannot be read stop the core
- **GIVEN** an agent whose `Version.Notes` returns the error `E`
- **WHEN** it starts and runs
- **THEN** `Run` returns `E`, and the journal holds no input of a version

### Requirement: What version-greeting stores
The capability SHALL store one `input.received` of the kind `version` per greeted version, a row of the table
`events` that `telegram-text-turn` states, with the origin `version:<version>`. A start on a version that has such
a row SHALL ask the journal for no append; the latest such row is the last greeted version. It has no table of its
own, and it reads and never writes `owner.greeted`. It keeps no secret.

#### Scenario: Pipeline: The last greeted version is read from the journal after a restart
- **GIVEN** an agent of the version `1.2.0.0` with notes of `1.1.0.0` and `1.2.0.0`, whose journal holds the
  `input.received` with the origin `version:1.1.0.0`
- **WHEN** it starts and runs
- **THEN** `Version.Notes` is called with `1.1.0.0`

#### Scenario: Pipeline: A start on a greeted version asks the journal for nothing
- **GIVEN** an agent of the version `1.2.3.4` whose journal holds the `input.received` with the origin
  `version:1.2.3.4` and, after it, one with the origin `version:9.9.9.9`
- **WHEN** it starts and runs
- **THEN** the journal is asked for no append, and `Version.Notes` is not called

#### Scenario: A restart leaves no gap in the journal
- **GIVEN** the production installation that has greeted its owner on its version
- **WHEN** the core's container is restarted, the owner sends `hello`, and the table `events` is read with `psql`
- **THEN** the `seq` of the `input.received` of `hello` follows the last `seq` before the restart

### Requirement: version-greeting reads no variable of its own and uses no library
The capability SHALL read no variable of its own: the greeting goes to `DUQ_DEFAULT_CHANNEL`, which
`telegram-text-turn` states, and the version is the file `internal/version/VERSION`, never configuration. It SHALL
use the standard library only, `embed` and `fmt`; nothing of it is written by hand in place of a library.

#### Scenario: A deployment greets without a variable of the version
- **GIVEN** the production installation, whose `.env` holds no variable that names a version
- **WHEN** the pipeline deploys a commit with a new `internal/version/VERSION`
- **THEN** the owner receives one greeting that names that version
