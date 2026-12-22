## MODIFIED Requirements

### Requirement: The core compacts the context at the limit
The limit of the context is what one request of the engine carries, as the adapter of the engine the core runs on
measures it; no variable sets it. Before a model call of a turn, while one request does not carry the context of
that call, the core SHALL have the model summarise the old part of the conversation in one call and SHALL append the
summary as `context.compacted` between the `turn.started` and the `model.replied` of that turn. No call SHALL be
given a context one request does not carry.

#### Scenario: Context under the limit is not compacted
- **GIVEN** a running core with one kept turn, whose context one request of the engine carries with the next two turns
- **WHEN** the owner sends `one`, then `two`, and both answers arrive
- **THEN** the table `events` holds no new `context.compacted`

#### Scenario: Context over the limit is compacted
- **GIVEN** a running core with one kept turn, whose context one request of the engine does not carry with the
  owner's next message
- **WHEN** the owner sends a message and the answer arrives
- **THEN** the events of that turn are, in order, `input.received`, `turn.started`, `context.compacted`,
  `model.replied`, `turn.finished`, `answer.delivered`

#### Scenario: Latest message reaches the model in a conversation larger than one request
- **GIVEN** a running core on an engine with sessions, whose journal holds more turns than one request of the engine
  carries, and whose latest turn failed
- **WHEN** the owner sends `What did I just ask you to remember?` after `Remember the word heron.`
- **THEN** the turn holds a `context.compacted` before its `model.replied`, and the answer contains `heron`

#### Scenario: Pipeline: A context over the engine's request is compacted before the call
- **GIVEN** an agent with no kept turn, whose journal holds two answered turns, and an engine whose one request
  carries either of them with the summarising instruction and not both with the owner's next message
- **WHEN** the owner sends `third`
- **THEN** the engine is called twice, each time with a request it carries: the summarising call of the first turn,
  then, in no session, the summary, the second turn word for word and `third`

#### Scenario: Pipeline: A context far over the engine's request is compacted until it fits
- **GIVEN** an agent with no kept turn, whose journal holds three answered turns, and an engine whose one request
  carries one of them with the summary and the summarising instruction and not two with the owner's next message
- **WHEN** the owner sends `fourth`
- **THEN** the turn holds two `context.compacted`, through the first turn and through the second, and the third call
  carries the summary, the third turn word for word and `fourth`

### Requirement: A compaction summarises what is older than the latest turns
The summarising call SHALL carry the previous summary, when there is one, the turns older than the
`DUQ_CONTEXT_KEEP_TURNS` latest that started before the current one, or every earlier turn when none is older, and
the instruction of Duq: of those turns, from the oldest, as many as one request of the engine carries. When it does
not carry the oldest, the turn SHALL fail with the error of the scenario below and no call is made. A context SHALL
hold one summary at most.

#### Scenario: Compaction with nothing older summarises every earlier turn
- **GIVEN** a running core with five kept turns, whose context reaches the limit with its first turn
- **WHEN** the owner sends a second message
- **THEN** the summarising call carries the messages of the first turn, then the instruction of Duq

#### Scenario: Second compaction summarises the previous summary
- **GIVEN** a running core with one kept turn that has compacted its context once
- **WHEN** its context reaches the limit again and the owner sends a message
- **THEN** the summarising call carries the previous summary, then the messages of the earlier turns that the
  previous summary does not reach except the latest of them, then the instruction of Duq
- **AND** the context of the following call holds only the new summary

#### Scenario: Pipeline: A turn larger than the engine's request fails the turn
- **GIVEN** an agent whose journal holds one answered turn, and an engine whose one request does not carry that turn
  with the summarising instruction
- **WHEN** the owner sends `second`
- **THEN** the answer is
  `Turn failed: context compaction failed: the oldest turn of the context is larger than one request of the engine carries`
- **AND** the engine is not called

### Requirement: context-compaction is built of these packages
The capability SHALL be built in `internal/agent` (`turns.go`, `context.go`, `events.go` and the embedded
`compaction.md`), on the port `engine.Engine` and the measure `adapter.Adapter.Fits`, which the application is given
and does not import. Each engine adapter SHALL hold its bound as one constant, in bytes of the text it sends:
`antigravity` 191,589, the most the Antigravity CLI was measured to give the model whole; `claude` and `native`
150,000.

#### Scenario: Pipeline: The summarising call is a call of the engine port
- **GIVEN** an agent with one kept turn whose context has reached the limit
- **WHEN** the owner sends a message
- **THEN** the engine's `Step` is called twice: first with the text of `compaction.md` as its last message, no
  tools, no session and no watcher, then with the turn's context

#### Scenario: Pipeline: An engine adapter measures a context against its one request
- **GIVEN** the adapters `antigravity`, `claude` and `native`
- **WHEN** each is asked whether a context fits whose text, as the adapter sends it, is its bound, and one byte more
- **THEN** each answers that the first fits and the second does not

## ADDED Requirements

### Requirement: The kept turns come from the configuration
The core SHALL read `DUQ_CONTEXT_KEEP_TURNS`, an `environment.NonNegative` without a default in code, refused when
absent, empty, not a number or below zero, and give it to the application as `agent.Parts.KeepTurns`.
`.env.example` SHALL list it, and the installer SHALL add it to an existing configuration. `cmd/duq` SHALL give the
application, as `agent.Parts.Fits`, the measure of the adapter of `DUQ_ENGINE`; an agent without it SHALL NOT be
built.

#### Scenario: Core refuses a number of kept turns below zero
- **WHEN** the core is started with `DUQ_CONTEXT_KEEP_TURNS` set to `-1`
- **THEN** it exits with a non-zero code and its error names `DUQ_CONTEXT_KEEP_TURNS`

#### Scenario: Installer adds the kept turns to an existing configuration
- **GIVEN** an install directory whose `.env` has no `DUQ_CONTEXT_KEEP_TURNS`
- **WHEN** `duq install` runs there
- **THEN** the `.env` holds it with the value of `.env.example`, and every other value is kept

## REMOVED Requirements

### Requirement: The limits reach the application as agent.Limits
**Reason**: `DUQ_CONTEXT_LIMIT` and `agent.Limits` are deleted: the bound of the context is the engine adapter's.
What the requirement stated of `DUQ_CONTEXT_KEEP_TURNS` is stated by `The kept turns come from the configuration`.
**Migration**: None. A line `DUQ_CONTEXT_LIMIT` left in an existing `.env` is read by nothing.

### Requirement: The limits come from the configuration
**Reason**: It read `DUQ_CONTEXT_LIMIT`, which is deleted: the bound of the context is the engine adapter's. What it
stated of `DUQ_CONTEXT_KEEP_TURNS` is stated by `The kept turns come from the configuration`.
**Migration**: None. A line `DUQ_CONTEXT_LIMIT` left in an existing `.env` is read by nothing.
