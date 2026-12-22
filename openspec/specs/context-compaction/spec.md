# context-compaction Specification

## Purpose

A conversation with Duq has no end and its owner never starts a new one. When the context of a model call reaches
its limit, the core has the model summarise the old part of the conversation, records the summary in the journal, and
goes on with the summary and the latest turns. This spec states when that happens, what the model gets, and what a
failure does.

## Requirements

### Requirement: The core compacts the context at the limit
The size of the context is the sum of the input and output token counts of the latest `model.replied` after the
latest `context.compacted`, or zero. Before a model call of a turn, when the size is `DUQ_CONTEXT_LIMIT` or more, the
core SHALL have the model summarise the old part of the conversation in one call and SHALL append the summary as
`context.compacted` between the `turn.started` and the `model.replied` of that turn.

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

### Requirement: The model gets the summary and the latest turns
After a compaction the core SHALL give the model, in every call, the system text of Duq, the latest summary, and the
messages of the turns the summary does not reach, word for word. It SHALL name no engine session in the first call
after a compaction. The summarised messages SHALL stay in the journal.

#### Scenario: Model gets the latest turns word for word
- **GIVEN** a running core with one kept turn that has compacted its context
- **WHEN** the owner sends a message
- **THEN** the engine's call carries the system text of Duq, the summary of the latest `context.compacted`, and the
  messages of the turns that summary does not reach, word for word
- **AND** the first call after the compaction names no engine session

#### Scenario: Summarised messages stay in the journal
- **GIVEN** a running core that has compacted its context
- **WHEN** the table `events` is read
- **THEN** it holds the `input.received` and the `model.replied` of every summarised turn

#### Scenario: Compacted conversation survives a restart
- **GIVEN** a running core with one kept turn whose latest compaction summarised the turn in which the owner sent
  `My word is tea.`
- **WHEN** the core is restarted and the owner sends `What is my word?`
- **THEN** the answer contains `tea`

### Requirement: A compaction summarises what is older than the latest turns
The summarising call SHALL carry the previous summary, when there is one, then the messages of every turn older than
the `DUQ_CONTEXT_KEEP_TURNS` latest turns that started before the current one, then the instruction of Duq. When no
turn is older than those, it SHALL carry every turn that started before the current one. A context SHALL hold one
summary at most.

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

### Requirement: A compaction is recorded in the journal
The data of `context.compacted` SHALL hold the summary, the `seq` of the `input.received` of the latest summarised
turn, and the input and output token counts the engine reported for the summarising call. The event SHALL name the
turn before whose model call it was made.

#### Scenario: Compaction event holds the summary
- **GIVEN** a running core with one kept turn
- **WHEN** a turn compacts the context
- **THEN** the data of its `context.compacted` row holds the summary the model returned, `through` equal to the `seq`
  of the `input.received` of the latest summarised turn, and the token counts the engine reported for the
  summarising call
- **AND** its `turn` is the `seq` of the `input.received` of the turn that compacted

### Requirement: A failed compaction fails the turn
When the summarising call returns an error, the core SHALL finish the turn with the error
`context compaction failed: ` followed by the cause, and SHALL append no `context.compacted`. A summary without text
is an error of the engine. The core SHALL make no model call with a context it could not compact. An error of the
journal when `context.compacted` is appended is the loss of the database: it SHALL stop the core and SHALL NOT be
written as the turn's failure.

#### Scenario: Failed compaction fails the turn
- **GIVEN** a running core whose context has reached the limit
- **WHEN** the owner sends `hello` and the summarising call returns an error
- **THEN** the answer starts with `Turn failed: context compaction failed: `
- **AND** that turn has no `context.compacted` and no `model.replied`

#### Scenario: Empty summary fails the turn
- **GIVEN** a running core whose context has reached the limit
- **WHEN** the owner sends `hello` and the summarising call returns no text
- **THEN** the answer is `Turn failed: context compaction failed: the engine returned no text.`

#### Scenario: Pipeline: A journal that refuses the summary stops the core
- **GIVEN** an agent whose context has reached the limit, and a journal whose append of `context.compacted` fails
  with the error `E` while its other appends succeed
- **WHEN** the owner sends `hello`
- **THEN** `Run` returns `E`, and the journal holds no `turn.finished` of that turn

### Requirement: The limits come from the configuration
The core SHALL read `DUQ_CONTEXT_LIMIT`, a positive number of tokens, and `DUQ_CONTEXT_KEEP_TURNS`, a number of
turns that is zero or more, from its environment, and SHALL refuse to start without either. `.env.example` SHALL
list both, and the installer SHALL add them to an existing configuration.

#### Scenario: Core refuses to start without the context limit
- **WHEN** the core is started without `DUQ_CONTEXT_LIMIT`
- **THEN** it exits with a non-zero code and its error names `DUQ_CONTEXT_LIMIT`

#### Scenario: Core refuses a context limit of zero
- **WHEN** the core is started with `DUQ_CONTEXT_LIMIT` set to `0`
- **THEN** it exits with a non-zero code and its error names `DUQ_CONTEXT_LIMIT`

#### Scenario: Core refuses a negative number of kept turns
- **WHEN** the core is started with `DUQ_CONTEXT_KEEP_TURNS` set to `-1`
- **THEN** it exits with a non-zero code and its error names `DUQ_CONTEXT_KEEP_TURNS`

#### Scenario: Installer adds the context limits to an existing configuration
- **GIVEN** an install directory whose `.env` has neither `DUQ_CONTEXT_LIMIT` nor `DUQ_CONTEXT_KEEP_TURNS`
- **WHEN** `duq install` runs there
- **THEN** the `.env` holds both with the values of `.env.example`, and every other value is kept

### Requirement: context-compaction is built of these packages
The capability SHALL be built in `internal/agent` alone: in `turns.go` the summarising call before a turn's model
call; in `context.go` the choice of the latest summarised turn and the summary's block; in `events.go` the stored
form and the fold of `context.compacted`; and the file `compaction.md`, the summarising instruction, embedded. It
SHALL use the port `engine.Engine` and no other package of its own.

#### Scenario: Pipeline: The summarising call is a call of the engine port
- **GIVEN** an agent with one kept turn whose context has reached the limit
- **WHEN** the owner sends a message
- **THEN** the engine's `Step` is called twice: first with the text of `compaction.md` as its last message, no
  tools, no session and no watcher, then with the turn's context

### Requirement: The summary's block is built by the application
The application SHALL give the engine, as `engine.Request.Summary`, the summary wrapped as
`<conversation_summary>`, a line break, the summary, a line break, `</conversation_summary>`, built by one function
of `context.go` called at both places that set it; an empty summary stays empty. The journal SHALL keep the
summary's text alone. No engine adapter SHALL build the block.

#### Scenario: Pipeline: The engine is given the summary in its block
- **GIVEN** a journal whose latest `context.compacted` holds the summary `The owner's word is tea.`
- **WHEN** the model call of the next turn is made
- **THEN** its `Summary` is `<conversation_summary>`, a line break, `The owner's word is tea.`, a line break and
  `</conversation_summary>`

### Requirement: What context-compaction stores
The capability SHALL store one row `context.compacted` of the table `events`, which `telegram-text-turn` states,
per compaction, and no table of its own: the summary must survive a restart, and the journal is the one place of
the conversation. Its `data` SHALL be `{"summary":"<text>","through":<seq>,"usage":{...}}`. It keeps no secret.

#### Scenario: Pipeline: A compaction read from the journal cuts the context
- **GIVEN** a journal with three answered turns and a `context.compacted` whose `through` is the `seq` of the
  second turn's `input.received`
- **WHEN** the agent starts and the owner sends a message
- **THEN** the model call carries that summary and the messages of the third turn and of the new one only

### Requirement: The limits reach the application as agent.Limits
`cmd/duq` SHALL read `DUQ_CONTEXT_LIMIT`, an `environment.Positive`, refused by `internal/environment` when
absent, empty, not a number or not above zero, and `DUQ_CONTEXT_KEEP_TURNS`, an `int`, refused when absent, empty,
not a number, or below zero with `DUQ_CONTEXT_KEEP_TURNS: below zero: <n>`. It SHALL give them as
`agent.Limits{Tokens int64, KeepTurns int}`. Neither has a default in code.

#### Scenario: Pipeline: A context limit that is not a number stops the core
- **WHEN** the core is started with `DUQ_CONTEXT_LIMIT` set to `many`
- **THEN** it exits with a non-zero code and its error names `DUQ_CONTEXT_LIMIT`

### Requirement: The libraries of context-compaction
The capability SHALL use no library: the summary is the model's, asked through the engine port, and the vendor's
own compaction is switched off (`A-11`). The choice of the turns to summarise is written by hand, since it is the
rule of this capability and nothing else.

#### Scenario: Pipeline: A compaction with zero kept turns summarises every earlier turn
- **GIVEN** an agent with `KeepTurns` 0 and two answered turns, at the context limit
- **WHEN** the owner sends a third message
- **THEN** the summarising call carries the messages of both earlier turns, and `through` of its
  `context.compacted` is the `seq` of the second turn's `input.received`

### Requirement: A compaction that keeps as many turns as came before summarises all of them
When the turns that started before the current one are exactly `DUQ_CONTEXT_KEEP_TURNS`, no turn is older than the
kept ones: the summarising call SHALL carry every one of them, as it does when they are fewer.

#### Scenario: Pipeline: A compaction that keeps as many turns as came before summarises all of them
- **GIVEN** an agent with two kept turns whose context reaches the limit with its second turn
- **WHEN** the owner sends a third message
- **THEN** the summarising call carries the messages of the first and the second turn, then the instruction of Duq,
  and `context.compacted` names the second turn as the latest summarised
