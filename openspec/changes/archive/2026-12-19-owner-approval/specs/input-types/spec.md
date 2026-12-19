## MODIFIED Requirements

### Requirement: An input names its kind
The data of every `input.received` SHALL hold `"kind"`: `message` for a channel message, `version` for a new-version
notice, or `approval` for the owner's press on an approval card. The core SHALL identify version and approval inputs by
their kind. An `input.received` of any other kind, or of none, SHALL stop core startup with
`duq: event <seq>: unknown input kind "<kind>"` and exit code 1.

#### Scenario: An input is a fact of the journal with its kind
- **GIVEN** the production installation made by the install command of this change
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
