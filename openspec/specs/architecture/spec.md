# architecture Specification

## Purpose

Duq is one agent. Its core owns the conversation: every fact of a turn is kept in one journal, everything that starts
a turn enters through one inbox, and the model, the channels and everything else outside the core are reached through
ports whose contracts are checked by conformance suites. This spec states those contracts and the mechanical checks
that keep the code inside them.

In the engine scenarios "a call with the messages A, B" means one call of the engine with the system text `be brief`
and the context of those messages in that order; `u:X` is a user message with the text X and `a:X` is a model message
with the text X. In the channel scenarios "the platform delivers X" means: the test makes the platform double deliver
a text message X of the owner in the place the channel serves.

Scenario titles are unique. A scenario whose title starts with `Pipeline:` is executed by a pipeline run; every other
scenario is executed by a Go test named `Test` followed by the title in CamelCase.

## Requirements

### Requirement: The journal records every turn
The core SHALL append every fact of a turn to the table `events` and SHALL never change or delete a row of it. An
answered and delivered turn SHALL leave, in this order: `input.received`, `turn.started`, `model.replied`,
`turn.finished`, `answer.delivered`. A failed turn SHALL leave no `model.replied`, and its `turn.finished` SHALL hold
the cause. Every event after `input.received` SHALL name the `input.received` of its turn.

#### Scenario: Answered turn is recorded
- **GIVEN** a running core with the engine double and an empty journal
- **WHEN** the owner sends `hello` and the answer arrives
- **THEN** the table `events` holds five rows whose types are, by ascending `seq`: `input.received`, `turn.started`,
  `model.replied`, `turn.finished`, `answer.delivered`
- **AND** the first row has `turn` null, and the other four rows have `turn` equal to the `seq` of the first
- **AND** the data of `turn.finished` holds no error

#### Scenario: Failed turn is recorded
- **GIVEN** a running core with the engine double and an empty journal
- **WHEN** the owner sends `!fail` and the failure message arrives
- **THEN** the types in the table `events` are `input.received`, `turn.started`, `turn.finished`, `answer.delivered`
- **AND** the data of `turn.finished` holds a non-empty error

### Requirement: Journal events have one form
The data of `input.received` SHALL hold the channel, the address to answer to, and the message of the user; the event
SHALL carry the origin of the input. The data of `model.replied` SHALL hold the message of the model, the input and
output token counts the engine reported, and the engine session. A message SHALL have a role, `user` or `assistant`,
and parts, each a `text` or a `reasoning` with its content.

#### Scenario: Events hold the messages of a turn
- **GIVEN** a running core with the engine double and an empty journal
- **WHEN** the owner sends `hello` and the answer arrives
- **THEN** the `input.received` row has the origin `telegram:<update id>`, and its data holds the channel
  `telegram`, the owner's chat identifier as the address, and the message
  `{"role":"user","parts":[{"type":"text","content":"hello"}]}`
- **AND** the data of `model.replied` holds the message
  `{"role":"assistant","parts":[{"type":"reasoning","content":"thinking: hello"},{"type":"text","content":"echo: hello"}]}`,
  the usage `{"input_tokens":100,"output_tokens":10}` and a non-empty session

### Requirement: Everything that starts a turn enters through the inbox
An input SHALL become a turn only by being published to the bus subject `duq.inbox` as a `duq.inbox.v1.Input`, which
names the origin, the channel, the address and the text. The core SHALL append one `input.received` per origin: an
input whose origin the journal already holds SHALL be acknowledged and change nothing.

#### Scenario: Input published twice is recorded once
- **GIVEN** a running core with the engine double
- **WHEN** a bus client publishes to `duq.inbox` twice the same `Input` with the origin `test:1`, the channel
  `telegram`, the owner's chat identifier as the address and the text `hello`
- **THEN** the Telegram double records exactly one `sendMessage`, with the text `echo: hello`
- **AND** the table `events` holds exactly one row with the origin `test:1`

### Requirement: An invalid input is dropped
A message on `duq.inbox` that cannot be decoded, lacks an origin, or names a channel the core does not run SHALL be
dropped with one error line in the log. The core SHALL keep running.

#### Scenario: Undecodable input is dropped
- **GIVEN** a running core with the engine double
- **WHEN** a bus client publishes the bytes `0xFF 0xFF` to `duq.inbox`, and then the owner sends `hello`
- **THEN** the core's log holds one line with the level `ERROR` and the message `input dropped`
- **AND** the Telegram double records one `sendMessage` with the text `echo: hello`

#### Scenario: Input for an unknown channel is dropped
- **GIVEN** a running core with the engine double
- **WHEN** a bus client publishes to `duq.inbox` an `Input` with the origin `test:2` and the channel `nothing`, and
  then the owner sends `hello`
- **THEN** the table `events` holds no row with the origin `test:2`
- **AND** the Telegram double records one `sendMessage` with the text `echo: hello`

### Requirement: The model gets the context from the journal
For every model call the core SHALL give the engine the system text of Duq, the latest summary when there is one,
and the messages of the turns the summary does not reach, in journal order. It SHALL name the engine session of the
latest `model.replied` after the latest `context.compacted`, when there is one. The runtime SHALL get Duq's system
text in place of its own and none of its built-in tools.

#### Scenario: Model is told the system text
- **WHEN** the owner sends `!system`
- **THEN** the answer is `echo: ` followed by the system text of Duq

#### Scenario: Model is offered no tools
- **WHEN** the owner sends `!tools`
- **THEN** the answer is `echo: none`

### Requirement: Every engine adapter passes one conformance suite
The engine conformance suite SHALL consist of the scenarios of this requirement, written against the engine
interface only, and SHALL run each of them once per registered adapter, each adapter against the double of its
runtime or of its provider. No test names an adapter. An adapter without sessions returns an empty session.

#### Scenario: Engine answers from a context
- **WHEN** a call with the message `u:hello` and no session runs
- **THEN** it returns a model message with the reasoning part `thinking: hello` and the text part `echo: hello`, and
  the usage of 100 input tokens and 10 output tokens

#### Scenario: Engine continues its session
- **GIVEN** a call with the message `u:one` has returned the session S
- **WHEN** a call with the messages `u:one`, `a:echo: one`, `u:!history` and the session S runs
- **THEN** it returns the text `echo: one` and the session S

#### Scenario: Engine builds a session from a context
- **WHEN** a call with the messages `u:one`, `a:echo: one`, `u:two`, `a:echo: two`, `u:!history` and no session runs
- **THEN** it returns the text `echo: one|two`

#### Scenario: Engine rebuilds a lost session
- **WHEN** a call with the messages `u:one`, `a:echo: one`, `u:!history` and a session the runtime does not know runs
- **THEN** it returns the text `echo: one` and a session other than the one it was given

#### Scenario: Engine resumes a session in a new process
- **GIVEN** a call with the message `u:one` has returned the session S and the engine has been closed
- **WHEN** a new engine runs a call with the messages `u:one`, `a:echo: one`, `u:!history` and the session S
- **THEN** it returns the text `echo: one` and the session S

#### Scenario: Engine gives the runtime the system text
- **WHEN** a call with the system text `be brief` and the message `u:!system` runs
- **THEN** it returns the text `echo: be brief`

#### Scenario: Engine gives the runtime no tools
- **WHEN** a call with the message `u:!tools` runs
- **THEN** it returns the text `echo: none`

#### Scenario: Engine rejects a permission request
- **WHEN** a call with the message `u:!act` runs
- **THEN** it returns an error whose text is `the model tried to use a tool; tools are not available yet.`
- **AND** a following call with the message `u:hello` returns the text `echo: hello`

#### Scenario: Engine reports a runtime failure
- **WHEN** a call with the message `u:!fail` runs
- **THEN** it returns an error
- **AND** a following call with the message `u:hello` returns the text `echo: hello`

#### Scenario: Engine reports a runtime that exits
- **WHEN** a call with the message `u:!exit` runs
- **THEN** it returns an error
- **AND** a following call with the message `u:hello` returns the text `echo: hello`

#### Scenario: Pipeline: engine conformance suite runs for every adapter
- **WHEN** the pipeline runs the tests
- **THEN** its log shows every scenario of this requirement once per registered adapter, all passed

### Requirement: Every channel adapter passes one conformance suite
The channel conformance suite SHALL consist of the scenarios of this requirement, written against the channel
interface only, and SHALL run each of them once per channel adapter, each adapter against the double of its platform.
No test names an adapter.

#### Scenario: Channel hands over an inbound message
- **WHEN** the platform delivers `hello` while the channel receives
- **THEN** the channel hands over one message with the text `hello`, a non-empty identifier and a non-empty address

#### Scenario: Channel offers again a message that was not accepted
- **GIVEN** the platform delivers `hello` and the receiver refuses it with an error
- **WHEN** the channel, whose receiving ended with that error, receives again
- **THEN** it hands over a message with the same identifier and the text `hello`

#### Scenario: Channel sends a text to an address
- **GIVEN** the channel has handed over a message with the address A
- **WHEN** the text `hi` is sent through the channel to A
- **THEN** the platform double records `hi` in the place the message came from

#### Scenario: Pipeline: channel conformance suite runs for every adapter
- **WHEN** the pipeline runs the tests
- **THEN** its log shows every scenario of this requirement once per channel adapter, all passed

### Requirement: The engine runtime is signed in with one command
`duq login` SHALL read `DUQ_ENGINE`, `DUQ_ENGINE_COMMAND` and `DUQ_ENGINE_DIR`, run the sign-in of that engine's
runtime with the terminal of the caller, and exit with the code 0 when the runtime reports success. What the sign-in
stores SHALL be what the core's engine later runs with. When a variable is absent or invalid or the sign-in fails,
`duq login` SHALL write one line `duq: <error>` to standard error and exit with code 1.

#### Scenario: Login signs the runtime in
- **GIVEN** `DUQ_ENGINE_COMMAND` naming the engine double and an empty `DUQ_ENGINE_DIR`
- **WHEN** `duq login` is run
- **THEN** it exits with code 0 and its standard output holds the double's line `signed in`
- **AND** a core started with the same variables answers the owner's `!account` with `echo: signed in`

#### Scenario: Login reports a missing runtime
- **GIVEN** `DUQ_ENGINE_COMMAND` naming a file that does not exist
- **WHEN** `duq login` is run
- **THEN** it exits with code 1 and standard error is one line that starts with `duq: ` and contains
  `DUQ_ENGINE_COMMAND`

#### Scenario: Extra argument after login
- **WHEN** `duq login extra` is run
- **THEN** the exit code is 1 and standard error is `duq: unexpected argument: extra`

### Requirement: Every scenario has a test
The test suite SHALL fail when a scenario has no Go test of its name. It reads every spec under `openspec/specs/` and
every spec delta under `openspec/changes/` outside `archive`; a requirement that a delta modifies or removes is taken
from the delta. Scenarios whose title starts with `Pipeline:` are exempt.

#### Scenario: Every scenario is executed by a test
- **WHEN** the specs and the spec deltas are read and the test functions under `test/` are listed
- **THEN** every scenario that is not a pipeline scenario has a test function of its name

### Requirement: Production runs the target architecture
After the deployment of this change the production server SHALL answer the owner through the runtime that runs in the
core's container, signed in there with `duq login`.

#### Scenario: Pipeline: production answers through the core's engine
- **GIVEN** the deployment job of the change's last commit is green and `duq login` has been run once on the server
- **WHEN** the owner writes `Reply with the single word: pong` to the bot in Telegram
- **THEN** the owner's chat receives a message whose text contains `pong`
- **AND** the production journal holds that turn's five events, the last one `answer.delivered`
- **AND** after the owner writes `What is your name? Answer in one word.`, the chat receives a message whose text
  contains `Duq`
- **AND** after the core's container is restarted and the owner writes
  `Which single word did I ask you to reply with?`, the chat receives a message whose text contains `pong`

### Requirement: Every engine adapter gives the runtime the summary
The engine conformance suite SHALL also consist of the scenarios of this requirement. An adapter SHALL give the
runtime the summary of a call as the part of the conversation that precedes its messages, and SHALL report the token
counts the runtime reported.

#### Scenario: Engine gives the runtime the summary
- **WHEN** a call with the summary `earlier: tea`, the message `u:!summary` and no session runs
- **THEN** it returns the text `echo: earlier: tea`

#### Scenario: Engine gives the runtime the summary before the messages
- **WHEN** a call with the summary `earlier: tea`, the messages `u:one`, `a:echo: one`, `u:!history` and no session
  runs
- **THEN** it returns the text `echo: one`

#### Scenario: Engine without a summary gives none
- **WHEN** a call with the message `u:!summary` and no session runs
- **THEN** it returns the text `echo: none`

#### Scenario: Engine reports the usage of the runtime
- **WHEN** a call with the message `u:!usage 2000` runs
- **THEN** it returns the usage of 2000 input tokens and 10 output tokens

### Requirement: Every engine adapter bounds a call and names its failures
The engine conformance suite SHALL also consist of the scenarios of this requirement. A call that takes longer than
the time limit of the engine's configuration SHALL fail with `the model did not answer in time.` An answer the model
did not finish SHALL fail with `the model's answer was cut off at its length limit.`, a refusal with
`the model refused to answer.`, and an answer without text with `the engine returned no text.`

#### Scenario: Engine ends a call at the time limit
- **GIVEN** an engine with the time limit of one second
- **WHEN** a call with the message `u:!hold gate` runs and the gate is never opened
- **THEN** it returns an error whose text is `the model did not answer in time.`
- **AND** a following call with the message `u:hello` returns the text `echo: hello`

#### Scenario: Engine reports an answer that was cut off
- **WHEN** a call with the message `u:!cut` runs
- **THEN** it returns an error whose text is `the model's answer was cut off at its length limit.`

#### Scenario: Engine reports a refusal
- **WHEN** a call with the message `u:!refuse` runs
- **THEN** it returns an error whose text is `the model refused to answer.`

#### Scenario: Engine reports an answer without text
- **WHEN** a call with the message `u:!silent` runs
- **THEN** it returns an error whose text is `the engine returned no text.`

#### Scenario: Engine takes user messages in a row
- **WHEN** a call with the messages `u:one`, `u:!history` and no session runs
- **THEN** it returns the text `echo: one`

### Requirement: Models are named by level in one table
The file `models.json` SHALL be the only place that names a model: for each of the levels `default`, `cheap` and
`strong` it names the model of every engine adapter. The core SHALL make every call on the model of the level
`default` of its engine, and SHALL read no model from its environment.

#### Scenario: Table names a model of every level for every adapter
- **WHEN** the table is read
- **THEN** each of the levels `default`, `cheap` and `strong` names a model for every registered engine adapter, and
  the table has no other level and no other adapter

#### Scenario: Core calls the model of the default level
- **GIVEN** a running core
- **WHEN** the owner sends `!model`
- **THEN** the answer is `echo: ` and the model the table names for the level `default` of the core's engine

#### Scenario: Model of the environment is not read
- **GIVEN** a core started with `DUQ_ENGINE_MODEL=m-1` in its environment
- **WHEN** the owner sends `!model`
- **THEN** the answer is `echo: ` and the model of the table

### Requirement: What a sign-in obtains is kept in the database
A key or a token that the sign-in of an engine hands to Duq SHALL be kept in the table `credentials` of the core's
database and nowhere else: not in a file and not in `.env`. A runtime that signs in by itself and keeps its own
sign-in files keeps them in the engine's directory.

#### Scenario: Sign-in survives a new engine directory
- **GIVEN** an engine whose sign-in hands Duq a key or a token, signed in
- **WHEN** the engine's directory is emptied and `duq login --status` runs
- **THEN** it exits with 0

#### Scenario: Login without a database fails
- **GIVEN** an engine whose sign-in hands Duq a key or a token, and a database address nothing listens at
- **WHEN** `duq login` runs
- **THEN** it exits with a non-zero status and its error names `DUQ_POSTGRES_DSN`
