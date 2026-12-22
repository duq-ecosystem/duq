## MODIFIED Requirements

### Requirement: The core compacts the context at the limit
The size of the context is the sum of the input and output token counts of the latest `model.replied` after the
latest `context.compacted`, or zero. Before a model call of a turn, when the size is `DUQ_CONTEXT_LIMIT` or more, or
when the engine's runtime does not carry the call, the core SHALL have the model summarise the old part of the
conversation in one call and SHALL append the summary as `context.compacted` between the `turn.started` and the
`model.replied` of that turn.

#### Scenario: Context under the limit is not compacted
- **GIVEN** a running core with one kept turn and a limit above the size the next two turns reach
- **WHEN** the owner sends `one`, then `two`, and both answers arrive
- **THEN** the table `events` holds no new `context.compacted`

#### Scenario: Context over the limit is compacted
- **GIVEN** a running core with one kept turn, whose latest `model.replied` reports token counts that sum to the limit
  or more
- **WHEN** the owner sends a message and the answer arrives
- **THEN** the events of that turn are, in order, `input.received`, `turn.started`, `context.compacted`,
  `model.replied`, `turn.finished`, `answer.delivered`

#### Scenario: Pipeline: A context the runtime does not carry is compacted
- **GIVEN** an agent with one kept turn and a token limit no turn reaches, two answered turns, and an engine whose
  runtime does not carry a call that holds the messages of both
- **WHEN** the owner sends a third message
- **THEN** the engine's `Step` is called twice: first with the messages of the first turn and the text of
  `compaction.md`, then with the summary, the messages of the second turn and the third message
- **AND** `through` of the turn's one `context.compacted` is the `seq` of the first turn's `input.received`

## ADDED Requirements

### Requirement: The context fits what a fresh session of the runtime carries
The engine's runtime carries a model call when a fresh session of it, one that holds none of the earlier messages,
passes the call's whole prompt to the model. While the runtime does not carry a turn's call, the core SHALL compact
again, one summarising call and one `context.compacted` each time. It SHALL make no model call the runtime does not
carry, whatever session the call names, and SHALL cut no text of the context itself.

#### Scenario: The latest message reaches the model in a fresh session of a long conversation
- **GIVEN** a running core whose engine's adapter names a bound, and a conversation under `DUQ_CONTEXT_LIMIT` whose
  prompt in a fresh session is larger than that bound
- **WHEN** the owner chooses that engine with `/engine`, so that its session is fresh, and sends
  `Repeat the word plover.`
- **THEN** the answer contains `plover`
- **AND** the events of that turn hold a `context.compacted` before its `model.replied`

#### Scenario: Pipeline: A context still not carried is compacted again
- **GIVEN** an agent with one kept turn, two answered turns, and an engine whose runtime carries every summarising
  call and carries a turn's call only when it holds no message of an earlier turn
- **WHEN** the owner sends a third message
- **THEN** that turn has two `context.compacted`, the first with `through` of the first turn and the second with
  `through` of the second
- **AND** the second summarising call carries the first summary, then the messages of the second turn, then the
  text of `compaction.md`
- **AND** the model call carries the second summary and the third message only

### Requirement: A summarising call fits the runtime
When the engine's runtime does not carry the summarising call of the turns a compaction names, the call SHALL carry
the oldest of them, in order, as many as the runtime carries with the previous summary and the instruction of Duq,
and its `context.compacted` SHALL reach the latest turn the call carried. This narrows `A compaction summarises
what is older than the latest turns` for such a call and for no other.

#### Scenario: Pipeline: A summarising call carries the oldest turns the runtime carries
- **GIVEN** an agent with `KeepTurns` 0, three answered turns, and an engine whose runtime carries a call only
  when it holds the messages of two answered turns at most
- **WHEN** the owner sends a fourth message
- **THEN** the summarising call carries the messages of the first and the second turn, then the text of
  `compaction.md`, and `through` of its `context.compacted` is the `seq` of the second turn's `input.received`
- **AND** the model call carries that summary, the messages of the third turn and the fourth message

### Requirement: An engine adapter says what its runtime carries
`adapter.Adapter` SHALL declare `Carries`, which says of an `engine.Request` whether a fresh session of the
adapter's runtime passes its prompt to the model whole, answered from the prompt the adapter gives a fresh session
and one constant of its package: the largest prompt, in bytes, its runtime was measured to pass. The Antigravity
adapter SHALL declare it. An adapter with no measured bound, the Claude Code CLI's and the native one, SHALL declare
none.

#### Scenario: Pipeline: An adapter says whether its runtime carries a call
- **GIVEN** an adapter that declares `Carries`
- **WHEN** it is asked of a request whose prompt in a fresh session is exactly as many bytes as its constant, and of
  the same request with one more byte in its last message
- **THEN** it answers yes to the first and no to the second

### Requirement: What a runtime carries reaches the application in agent.Limits
`cmd/duq` SHALL give the application the `Carries` of the adapter `DUQ_ENGINE` names as `agent.Limits.Carries`, a
`func(engine.Request) bool`, nil for an adapter that declares none; an engine with none carries every call. The
application SHALL ask it and SHALL NOT measure a prompt itself. No variable of the configuration holds what a
runtime carries.

#### Scenario: Pipeline: An engine that names no bound is compacted by tokens alone
- **GIVEN** an agent whose `Limits.Carries` is nil, with a token limit no turn reaches
- **WHEN** the owner sends ten messages and every answer arrives
- **THEN** the journal holds no `context.compacted`

### Requirement: A context that cannot fit the runtime fails the turn
When no turn started before the current one and the runtime does not carry the turn's call, the core SHALL finish
the turn with the error `this turn is larger than the engine's runtime takes.` When the runtime does not carry the
summarising call of the oldest turn alone, the error SHALL be `the oldest turn of the conversation is larger than
the engine's runtime takes.` The core SHALL call the engine for neither.

#### Scenario: Pipeline: A turn larger than the runtime takes fails
- **GIVEN** an agent with no answered turn and an engine whose runtime carries no call
- **WHEN** the owner sends `hello`
- **THEN** the answer is `Turn failed: this turn is larger than the engine's runtime takes.`
- **AND** the engine's `Step` is not called, and that turn has no `context.compacted` and no `model.replied`

#### Scenario: Pipeline: An oldest turn larger than the runtime takes fails the turn
- **GIVEN** an agent with one answered turn and an engine whose runtime carries no call that holds a message of
  that turn
- **WHEN** the owner sends a second message
- **THEN** the answer is
  `Turn failed: the oldest turn of the conversation is larger than the engine's runtime takes.`
- **AND** the engine's `Step` is not called, and that turn has no `context.compacted` and no `model.replied`
