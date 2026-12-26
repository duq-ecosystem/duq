## MODIFIED Requirements

### Requirement: An input names its kind
The data of every `input.received` SHALL hold `"kind"`: `message`, `version`, `approval`, `notice`, `signal` (connector resource update), `trigger` (fired time or event trigger), `talk` (committed fast-talker turn), or `command`. Any other or missing kind SHALL stop core startup with `duq: event <seq>: unknown input kind "<kind>"` and exit code 1.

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
  `example:8`, whose data hold `"command":"probe"`, and `"words":["one","two"]` and `"words":["x"]`

#### Scenario: Pipeline: A fired trigger is recorded with its kind
- **GIVEN** a started agent whose owner is known in the default channel
- **WHEN** `Agent.Trigger` is called with origin `trigger:t1:1700000000`, id `t1`, name `morning`, and prompt `Check status`
- **THEN** the journal holds one `input.received` of the kind `trigger` with `"trigger_id":"t1"` and `"trigger_name":"morning"`, and calling `Agent.Trigger` again with the same origin appends nothing

#### Scenario: Pipeline: The greeted version is read by the kind
- **GIVEN** a journal that holds an `input.received` of the kind `message` whose origin is `version:9.9.9.9`, and no
  input of the kind `version`
- **WHEN** an agent of the version `1.2.3.4` starts
- **THEN** it appends the input of the version `1.2.3.4`, with the notes of every version it has

#### Scenario: Pipeline: An input of an unknown kind stops the start
- **GIVEN** a journal whose event 7 is an `input.received` with `"kind": "reminder"`
- **WHEN** the agent starts
- **THEN** the start fails with `event 7: unknown input kind "reminder"`
