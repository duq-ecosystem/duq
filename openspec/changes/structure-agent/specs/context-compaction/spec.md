## REMOVED Requirements

### Requirement: Production compacts its context
**Reason**: it states one past deployment ("the commit of this change"), not what Duq does.
**Migration**: the requirement `The limits come from the configuration` keeps the installer that adds both limits to
an existing configuration, which is how production got them.

## ADDED Requirements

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

### Requirement: The budget of context-compaction
Of the 1 000 lines of working code of `internal/agent`, this capability SHALL take at most 60: 25 of `turns.go`, 20
of `events.go` and 15 of `context.go`; `compaction.md` is text and is not counted. Its tests in `internal/agent`
SHALL take at most 80 lines.

#### Scenario: The lines of the compaction are stated when its code changes
- **WHEN** a pull request changes the compaction in `internal/agent`
- **THEN** its description states the working lines of the package before and after, the number after not above
  1 000
