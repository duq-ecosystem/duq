## REMOVED Requirements

### Requirement: The notes of 0.0.0.0 do not promise a sign-in in the chat
**Reason**: its pipeline scenario demands a test that compares the file of the notes with words it must not hold,
which shows nothing.
**Migration**: the requirement `The notes of 0.0.0.0 are these five lines` keeps the lines and the production
scenario.

## ADDED Requirements

### Requirement: The notes of 0.0.0.0 are these five lines
`internal/version/notes/0.0.0.0.md` SHALL hold the five lines the scenario below gives and no other. None of them
SHALL say that the engine is signed in in the chat, since the engine is signed in on the installer's terminal.

#### Scenario: The greeting of 0.0.0.0 does not ask for a sign-in in the chat
- **GIVEN** the production installation, whose journal holds no input with the origin `version:0.0.0.0`
- **WHEN** the pipeline deploys the commit whose `internal/version/VERSION` holds `0.0.0.0`
- **THEN** the greeting the owner receives in Telegram does not say that the engine is signed in in the chat, and
  tells in the owner's language what these lines of the notes say:

```
- I talk with you in Telegram: write to me there in plain text and I answer.
- I keep our whole conversation and remember it after a restart.
- A long conversation goes on: I summarise its old parts myself.
- Only you, my owner, can talk to me; anyone else is told that I am private.
- When I come up on a new version, I tell you what it brought.
```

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
`cmd/duq` SHALL give the application `agent.Version{Name string; Notes func(last string) ([]Note, error)}`, where
`Note` is `{Version, Text string}`. `Notes` SHALL return the notes of every version after `last` up to `Name`,
oldest first; with `last` empty, or with no version after `last` up to `Name`, the note of `Name` alone. An error
of `Notes` SHALL stop the core.

#### Scenario: Pipeline: Notes that cannot be read stop the core
- **GIVEN** an agent whose `Version.Notes` returns the error `E`
- **WHEN** it starts and runs
- **THEN** `Run` returns `E`, and the journal holds no input of a version

### Requirement: What version-greeting stores
The capability SHALL store one `input.received` of the kind `version` per greeted version, a row of the table
`events` that `telegram-text-turn` states, with the origin `version:<version>`: the unique origin is what makes a
greeting happen once, and the latest such row is the last greeted version. It has no table of its own, and it reads
and never writes `owner.greeted`. It keeps no secret.

#### Scenario: Pipeline: The last greeted version is read from the journal after a restart
- **GIVEN** an agent of the version `1.2.0.0` with notes of `1.1.0.0` and `1.2.0.0`, whose journal holds the
  `input.received` with the origin `version:1.1.0.0`
- **WHEN** it starts and runs
- **THEN** `Version.Notes` is called with `1.1.0.0`

### Requirement: version-greeting reads no variable of its own and uses no library
The capability SHALL read no variable of its own: the greeting goes to `DUQ_DEFAULT_CHANNEL`, which
`telegram-text-turn` states, and the version is the file `internal/version/VERSION`, never configuration. It SHALL
use the standard library only, `embed` and `fmt`; nothing of it is written by hand in place of a library.

#### Scenario: A deployment greets without a variable of the version
- **GIVEN** the production installation, whose `.env` holds no variable that names a version
- **WHEN** the pipeline deploys a commit with a new `internal/version/VERSION`
- **THEN** the owner receives one greeting that names that version

### Requirement: The budget of version-greeting
Of the 1 000 lines of working code of `internal/agent`, this capability SHALL take at most 35: `greet.go` 30 and 5
of `events.go`; `version.md` is text and is not counted. Its tests in `internal/agent` SHALL take at most 80 lines.

#### Scenario: The lines of the greeting are stated when its code changes
- **WHEN** a pull request changes `internal/agent/greet.go`
- **THEN** its description states the working lines of the package before and after, the number after not above
  1 000
