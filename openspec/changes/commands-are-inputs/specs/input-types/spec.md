## MODIFIED Requirements

### Requirement: An input names its kind
The data of every `input.received` SHALL hold `"kind"`: `message` for a channel message, `version` for a
new-version notice, `approval` for a press on an approval card, `notice` for what the core tells the model of
something outside a turn, or `command` for a command of the core and a press on a choice of one. An
`input.received` of any other kind, or of none, SHALL stop core startup with
`duq: event <seq>: unknown input kind "<kind>"` and exit code 1.

#### Scenario: An input is a fact of the journal with its kind
- **GIVEN** the production installation
- **WHEN** the owner sends `hello`, and the table `events` is read with `psql`
- **THEN** the `input.received` of the version's greeting holds `"kind": "version"`, and the one of `hello` holds
  `"kind": "message"`

#### Scenario: A command is a fact of the journal with its kind
- **GIVEN** the production installation
- **WHEN** the owner sends `/connectors`, and the table `events` is read with `psql`
- **THEN** the latest `input.received` holds `"kind": "command"` and `"command": "connectors"`, and the table holds
  no row of the type `command.received` created after it

#### Scenario: Pipeline: A message and a version are recorded with their kinds
- **GIVEN** an agent of the version `1.2.3.4` on an empty journal
- **WHEN** it starts, and its channel hands it the text `hello` of the owner
- **THEN** the journal holds an `input.received` of the kind `version` with the origin `version:1.2.3.4`, and one of
  the kind `message` with the origin of the channel's message

#### Scenario: Pipeline: An approval press is recorded with its kind
- **GIVEN** an agent with an open approval `1-1`
- **WHEN** its channel hands it an approval press of the owner for `1-1`
- **THEN** the journal holds an `input.received` of the kind `approval` with the origin of the channel's callback update

#### Scenario: Pipeline: A command and a press on a choice are recorded with their kind
- **GIVEN** an agent given the recording command `probe`
- **WHEN** its channel hands it the owner's `/probe one two` with the identifier `7`, then the owner's press on the
  choice `probe:x` with the identifier `8`
- **THEN** the journal holds two `input.received` of the kind `command`, with the origins `example:7` and
  `example:8`, the command `probe`, and the words `one`, `two` and `x`

#### Scenario: Pipeline: The greeted version is read by the kind
- **GIVEN** a journal that holds an `input.received` of the kind `message` whose origin is `version:9.9.9.9`, and no
  input of the kind `version`
- **WHEN** an agent of the version `1.2.3.4` starts
- **THEN** it appends the input of the version `1.2.3.4`, with the notes of every version it has

#### Scenario: Pipeline: An input of an unknown kind stops the start
- **GIVEN** a journal whose event 7 is an `input.received` with `"kind": "reminder"`
- **WHEN** the agent starts
- **THEN** the start fails with `event 7: unknown input kind "reminder"`

### Requirement: What input-types stores
An input SHALL be one row of the table `events` of the type `input.received`, with `turn` null and `origin` set,
whose `data` is a JSON object of the keys `kind`, `channel`, `address`, `user` and `message`, with `command` for a
message that begins with a command and for a command of the core, `words` for a command of the core that has
words, and `approval_id` and `approved` for a press on an approval card. The capability SHALL keep no table of its
own and no secret.

#### Scenario: Pipeline: The data of a message's input holds its keys
- **GIVEN** an agent whose owner is known in its channel
- **WHEN** the channel hands over the text `hello` of the owner
- **THEN** the data of the `input.received` is a JSON object whose keys are `kind`, `channel`, `address`, `user`
  and `message`, and the message is `{"role":"user","parts":[{"type":"text","content":"hello"}]}`

#### Scenario: Pipeline: The data of a command's input holds its name and its words
- **GIVEN** an agent given the recording command `probe`
- **WHEN** the channel hands over the owner's `/probe one two`
- **THEN** the data of the `input.received` holds `"kind":"command"`, `"command":"probe"` and
  `"words":["one","two"]`
