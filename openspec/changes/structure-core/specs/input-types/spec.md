## MODIFIED Requirements

### Requirement: An input names its kind
The data of every `input.received` SHALL hold `"kind"`: `message` for a channel message, `version` for a new-version
notice, or `approval` for the owner's press on an approval card. The core SHALL identify version and approval inputs by
their kind. An `input.received` of any other kind, or of none, SHALL stop core startup with
`duq: event <seq>: unknown input kind "<kind>"` and exit code 1.

#### Scenario: An input is a fact of the journal with its kind
- **GIVEN** the production installation
- **WHEN** the owner sends `hello`, and the table `events` is read with `psql`
- **THEN** the `input.received` of the version's greeting holds `"kind": "version"`, and the one of `hello` holds
  `"kind": "message"`

#### Scenario: Pipeline: A message and a version are recorded with their kinds
- **GIVEN** an agent of the version `1.2.3.4` on an empty journal
- **WHEN** it starts, and its channel hands it the text `hello` of the owner
- **THEN** the journal holds an `input.received` of the kind `version` with the origin `version:1.2.3.4`, and one of
  the kind `message` with the origin of the channel's message

#### Scenario: Pipeline: An approval press is recorded with its kind
- **GIVEN** an agent with an open approval `1-1`
- **WHEN** its channel hands it an approval press of the owner for `1-1`
- **THEN** the journal holds an `input.received` of the kind `approval` with the origin of the channel's callback update

#### Scenario: Pipeline: The greeted version is read by the kind
- **GIVEN** a journal that holds an `input.received` of the kind `message` whose origin is `version:9.9.9.9`, and no
  input of the kind `version`
- **WHEN** an agent of the version `1.2.3.4` starts
- **THEN** it appends the input of the version `1.2.3.4`, with the notes of every version it has

#### Scenario: Pipeline: An input of an unknown kind stops the start
- **GIVEN** a journal whose event 7 is an `input.received` with `"kind": "reminder"`
- **WHEN** the agent starts
- **THEN** the start fails with `event 7: unknown input kind "reminder"`

## ADDED Requirements

### Requirement: input-types is built of these packages
The capability SHALL have no package of its own. The intake of an input and the table of its kinds, one entry per
kind, SHALL lie in `internal/agent`, the application, and an input SHALL be kept through the port `journal.Journal`
alone. No channel adapter and no other package SHALL append an `input.received`. The capability SHALL read no
variable and use no library.

#### Scenario: Pipeline: Only the application appends to the journal
- **WHEN** the linter checks a file of a channel adapter that imports `internal/journal`
- **THEN** it fails

### Requirement: What input-types stores
An input SHALL be one row of the table `events` of the type `input.received`, with `turn` null and `origin` set,
whose `data` is a JSON object of the keys `kind`, `channel`, `address`, `user` and `message`, with `command` for a
message that begins with a command, and `approval_id` and `approved` for a press. The capability SHALL keep no
table of its own and no secret.

#### Scenario: Pipeline: The data of a message's input holds its keys
- **GIVEN** an agent whose owner is known in its channel
- **WHEN** the channel hands over the text `hello` of the owner
- **THEN** the data of the `input.received` is a JSON object whose keys are `kind`, `channel`, `address`, `user`
  and `message`, and the message is `{"role":"user","parts":[{"type":"text","content":"hello"}]}`

### Requirement: The budget of input-types
The capability SHALL add no line outside `internal/agent`: 0 lines of working code and 0 lines of tests in a
package of its own. The intake and the table of kinds are counted in the budget of the application.

#### Scenario: The repository holds no package of input-types
- **GIVEN** the commit the production installation runs
- **WHEN** the packages of the repository are listed
- **THEN** none exists for the kinds of an input apart from `internal/agent`
