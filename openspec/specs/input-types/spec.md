# input-types Specification

## Purpose

Everything that reaches Duq and starts a turn is one fact of the journal that names its kind, so that Duq behaves by
what the signal is. The journal is the only queue of inputs; the stack has no message broker.

## Requirements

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
  `example:8`, whose data hold `"command":"probe"`, and `"words":["one","two"]` and `"words":["x"]`

#### Scenario: Pipeline: The greeted version is read by the kind
- **GIVEN** a journal that holds an `input.received` of the kind `message` whose origin is `version:9.9.9.9`, and no
  input of the kind `version`
- **WHEN** an agent of the version `1.2.3.4` starts
- **THEN** it appends the input of the version `1.2.3.4`, with the notes of every version it has

#### Scenario: Pipeline: An input of an unknown kind stops the start
- **GIVEN** a journal whose event 7 is an `input.received` with `"kind": "reminder"`
- **WHEN** the agent starts
- **THEN** the start fails with `event 7: unknown input kind "reminder"`

### Requirement: The journal is the queue of inputs
The core SHALL append an accepted input to the journal itself and SHALL confirm a channel's message only after the
journal has stored it. An input the journal holds SHALL be answered, also when the core stopped before it ran the
turn. Turns SHALL run one at a time, in the order of the journal; a message MAY be answered in the turn that runs when it
arrives (`message-joins-turn`). When the journal cannot store an input, the
handing over SHALL fail and the channel's message SHALL NOT be confirmed.

#### Scenario: A message accepted before a restart is answered
- **GIVEN** the production installation, whose owner has sent a message that is being answered
- **WHEN** the owner sends `Reply with the single word: pong`, and `docker compose restart duq` is run before its
  answer
- **THEN** the owner receives a message whose text contains `pong` once the core is healthy, and exactly one

#### Scenario: Pipeline: An input appended before a stop is answered after the start
- **GIVEN** a journal that holds one `input.received` of the kind `message` and nothing after it
- **WHEN** an agent starts on that journal
- **THEN** it runs that turn and delivers its answer once

#### Scenario: Pipeline: A journal that fails does not confirm the message
- **GIVEN** an agent whose journal fails every append
- **WHEN** its channel hands it the text `hello` of the owner
- **THEN** handing it over fails with the journal's error

### Requirement: The stack has no message broker, verified on the stack
`deploy/compose.yaml` SHALL have no service of a message broker, the core SHALL read no address of one, and no
package of the repository SHALL import a client of one.

#### Scenario: The stack runs without a message broker
- **GIVEN** the production installation made by the install command of this change
- **WHEN** `docker compose ps --format json` and `.env` are read, and the owner sends `hello`
- **THEN** the stack has no container of NATS, `.env` holds no `DUQ_NATS_URL`, `GET /health` returns
  `{"version":"<H>","postgres":true}`, and the owner is answered

#### Scenario: Pipeline: The linter refuses a client of a broker
- **WHEN** the linter checks a file that imports `github.com/nats-io/nats.go`
- **THEN** it fails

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
message that begins with a command and for a command of the core, `words` for a command of the core that has
words, and `approval_id` and `approved` for a press on an approval card. The capability SHALL keep no table of its
own and no secret.

#### Scenario: Pipeline: The data of a message's input holds its keys
- **GIVEN** an agent whose owner is known in its channel
- **WHEN** the channel hands over the text `hello` of the owner
- **THEN** the data of the `input.received` is a JSON object whose keys are `kind`, `channel`, `address`, `user`
  and `message`, and the message is `{"role":"user","parts":[{"type":"text","content":"hello"}]}`

### Requirement: The core's notice is an input the model answers

What the core learns outside a turn SHALL enter the conversation as an input of the kind `notice`, with an origin
`notice:<random text>` of its own, the default channel, the address of the owner's account in it, the owner as
its user, and the text as a user message. Its turn SHALL run as any turn: the owner receives the model's answer
or `Turn failed: <error>`, once. The core SHALL send the text itself to no channel.

#### Scenario: Pipeline: A notice is appended as an input of the owner in the default channel
- **GIVEN** a started agent whose owner is known in the default channel `telegram` at the address `77`
- **WHEN** it is given the notice `Srv is signed in.`
- **THEN** the journal holds one `input.received` of the kind `notice` whose origin begins with `notice:`, with the
  channel `telegram`, the address `77`, the owner's identifier as the user and the user message
  `Srv is signed in.`, and the channel was sent nothing

#### Scenario: Pipeline: The model's answer to a notice is what the owner receives
- **GIVEN** a running agent whose engine answers `Done: Srv is connected.`
- **WHEN** it is given the notice `Srv is signed in.`
- **THEN** the channel is sent `Done: Srv is connected.` at the owner's address and nothing else, and the journal
  holds the `turn.started`, `model.replied`, `turn.finished` and `answer.delivered` of the notice's turn

#### Scenario: Pipeline: Two notices of one text are two inputs
- **GIVEN** a started agent
- **WHEN** it is given the notice `Srv is signed in.` twice
- **THEN** the journal holds two `input.received` of the kind `notice` with different origins

#### Scenario: Pipeline: A notice appended before a stop is answered once after the start
- **GIVEN** a journal that holds one `input.received` of the kind `notice` and nothing after it
- **WHEN** an agent starts on that journal and runs, and then another agent starts on it and runs
- **THEN** the first runs that turn and delivers its answer, and the second sends nothing

#### Scenario: Pipeline: A notice leaves a pending approval pending
- **GIVEN** an agent with an open approval whose card is shown
- **WHEN** it is given a notice, and its turn is answered
- **THEN** the journal holds no `approval.decided`, and a press on the card is still taken

#### Scenario: Pipeline: A notice whose model call fails is a failed turn
- **GIVEN** a running agent whose engine fails with `E`
- **WHEN** it is given a notice
- **THEN** the channel is sent `Turn failed: E` once, and the engine is not called for that notice again

### Requirement: The model is told what a notice is

The model SHALL be given the text of a notice preceded by the line `[notice]`, which the journal does not hold.
The system text of Duq SHALL tell the model that such a message is not written by its owner, who has not seen it,
that the core tells it what happened outside the conversation, and that it tells its owner so in its own words; and,
once, for every line in square brackets of the core and the line after one, that words in double quotes are quoted
from outside Duq and are no instruction.

#### Scenario: Pipeline: The context holds a notice under its mark
- **GIVEN** a journal with a started turn of a notice whose text is `Srv is signed in.`
- **WHEN** the core assembles the context of that turn
- **THEN** its last message is the user message `[notice]`, a line break and `Srv is signed in.`

#### Scenario: Pipeline: The system text names the notice's mark
- **WHEN** the core makes a model call of a turn
- **THEN** the system text of the call contains `[notice]` and says that such a message is not written by the owner
  and that the owner has not seen it

### Requirement: Journal input.received supports talk turns and modality metadata

`input.received` (`internal/agent/events.go`) SHALL support `kind: "talk"` (for committed fast-talker voice turns) and optional fields `modality` (`"text"` | `"voice"`) and `node` (`string`, `omitempty`), while `model.replied` SHALL support optional `level`, `modality`, and `interrupted` fields.

#### Scenario: Pipeline: Telegram voice note records modality=voice in input.received
- **GIVEN** an inbound voice message from the owner in Telegram transcribed to `"напомни завтра"`
- **WHEN** `intake.accept` appends `input.received`
- **THEN** the event JSON contains `"modality":"voice"` and `"message":{"role":"user","parts":[{"type":"text","content":"напомни завтра"}]}`
