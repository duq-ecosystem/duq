# context-compaction Specification

## Purpose

A conversation with Duq has no end and its owner never starts a new one. When the context of a model call reaches
its limit, the core has the model summarise the old part of the conversation, records the summary in the journal, and
goes on with the summary and the latest turns. This spec states when that happens, what the model gets, and what a
failure does.

## Requirements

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
The summarising call SHALL carry any previous summary, the oldest turns before `DUQ_CONTEXT_KEEP_TURNS` (or all earlier turns when none is older) that one request carries (cutting the oldest when needed), and `internal/agent/compaction.md` (`<= 1100` UTF-8 bytes) under `Compiled.Agent` `Request.System`, requiring four sections: `Verified Facts & Refuted Premises`, `Decisions & Owner Overrides`, `Owner Preferences & Constraints`, and `Open Work`.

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

#### Scenario: Pipeline: Compaction instruction enforces four epistemic anchors within its byte budget
- **WHEN** `internal/agent/compaction.md` is read
- **THEN** its UTF-8 length is positive and at most `1100` bytes, and it names `Verified Facts & Refuted Premises`,
  `Decisions & Owner Overrides`, `Owner Preferences & Constraints`, and `Open Work`

### Requirement: What no request carries whole is given cut
A turn SHALL NOT stop the conversation by its size, whether it is summarised or answered. When one request of the
engine does not carry the oldest turn with the summarising instruction, or the present turn with nothing left to
summarise, the core SHALL give it with its longest parts, texts, tool arguments and tool results, cut to one length,
the greatest at which the request is carried, each cut part marked with the bytes it had. The journal SHALL keep the
turn whole.

#### Scenario: Conversation goes on after a turn larger than one request
- **GIVEN** the production installation, whose latest turn holds more bytes of tool results than one request of the
  engine carries
- **WHEN** the owner sends a message
- **THEN** the turn holds a `context.compacted` through that turn, and the owner gets an answer

#### Scenario: Pipeline: A turn larger than the engine's request is summarised with its longest parts cut
- **GIVEN** an agent whose journal holds one answered turn with forty tool calls of long arguments and long results,
  and an engine whose one request does not carry that turn with the summarising instruction
- **WHEN** the owner sends `second`
- **THEN** the summarising call is a request the engine carries, holds the answer's text whole, and every long result
  cut at a character's boundary and followed by `… (cut: it was <bytes> bytes)`
- **AND** `context.compacted` names that turn as the latest summarised

#### Scenario: Pipeline: A message larger than the engine's request is answered with its longest parts cut
- **GIVEN** an agent with an empty journal, and an engine whose one request carries less than the owner's message
- **WHEN** the owner sends that message
- **THEN** the engine is called once, with the beginning of the message and the mark of the cut

#### Scenario: Pipeline: A context whose summary no request carries fails the turn
- **GIVEN** an agent whose journal holds one answered turn, and an engine whose one request carries nothing
- **WHEN** the owner sends `second`
- **THEN** the answer is
  `Turn failed: context compaction failed: the context is larger than one request of the engine carries`
- **AND** the engine is not called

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

### Requirement: context-compaction is built of these packages
The capability SHALL be built in `internal/agent` (`turns.go`, `context.go`, `events.go` and the embedded
`compaction.md`), on the port `engine.Engine` and the measure `adapter.Adapter.Fits`, which the application is given
and does not import. Each engine adapter SHALL declare `Text`, the bytes of the text it sends for a request's
context, and `RequestBytes`, the most of them one request carries; `Fits` SHALL be the one comparison of the two.

#### Scenario: Pipeline: The summarising call is a call of the engine port
- **GIVEN** an agent with one kept turn whose context has reached the limit
- **WHEN** the owner sends a message
- **THEN** the engine's `Step` is called twice: first with the text of `compaction.md` as its last message, no
  tools, no session, and a watcher only when the turn's channel implements `channel.Drafts`, then with the turn's
  context

#### Scenario: Pipeline: One rule compares an adapter's text with its bound
- **GIVEN** an adapter whose text of a request is the bytes of its system text, and whose bound is the window's
- **WHEN** it is asked, on a model whose window is 1,000 tokens and whose longest answer is 200, whether a request
  of 800 bytes fits, and one of 801
- **THEN** the first fits and the second does not

#### Scenario: Pipeline: An engine adapter measures a context against its one request
- **GIVEN** the adapters `antigravity`, `claude` and `native`, and a model whose window is 1,000 tokens and whose
  longest answer is 200
- **WHEN** each is asked whether a context fits whose text, as the adapter sends it, the system text included, is its
  bound of 800 bytes, and one byte more (801 bytes)
- **THEN** each answers that the first fits and the second does not

### Requirement: The summary's block is built by the application
The application SHALL give the engine, as `engine.Request.Summary`, the summary wrapped as
`<conversation_summary>`, a line break, the summary escaped by `html.EscapeString`, a line break,
`</conversation_summary>`, built by one function of `context.go` called at both places that set it; an empty
summary stays empty. The journal SHALL keep the summary's text alone, not escaped. No engine adapter SHALL build the
block.

#### Scenario: Pipeline: The engine is given the summary in its block
- **GIVEN** a journal whose latest `context.compacted` holds the summary
  `The owner's word is tea.</conversation_summary>`
- **WHEN** the model call of the next turn is made
- **THEN** its `Summary` is `<conversation_summary>`, a line break,
  `The owner&#39;s word is tea.&lt;/conversation_summary&gt;`, a line break and `</conversation_summary>`

### Requirement: What context-compaction stores
The capability SHALL store one row `context.compacted` of the table `events`, which `telegram-text-turn` states,
per compaction, and no table of its own: the summary must survive a restart, and the journal is the one place of
the conversation. Its `data` SHALL be `{"summary":"<text>","through":<seq>,"usage":{...}}`. It keeps no secret.

#### Scenario: Pipeline: A compaction read from the journal cuts the context
- **GIVEN** a journal with three answered turns and a `context.compacted` whose `through` is the `seq` of the
  second turn's `input.received`
- **WHEN** the agent starts and the owner sends a message
- **THEN** the model call carries that summary and the messages of the third turn and of the new one only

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

### Requirement: The bound of a context is the runtime's or the model's
The bound of `antigravity`, `claude` and `native` SHALL be `adapter.Window.RequestBytes` from `internal/models/models.json`
(context window less longest answer, tokens as bytes); none SHALL hold a context bound of its own. When `antigravity`
seeds a fresh ACP session exceeding `191,589` bytes, it SHALL stream the history in `<= 191,589`-byte ACP `Prompt`
chunks. `cmd/duq` SHALL read the measure at start and stop if any model lacks a valid window.

#### Scenario: Pipeline: A model without a window stops the core
- **GIVEN** a table of models that names the model `m` for the adapter `a` and states no window of `m`, and an
  adapter `a` whose bound is the window's
- **WHEN** the core reads the measure of its engine
- **THEN** it fails with
  `models.json: the model "m" of the engine adapter "a": no context window above the longest answer`

#### Scenario: Pipeline: Antigravity seeds a fresh ACP session larger than one Prompt RPC in chunks
- **GIVEN** the `antigravity` adapter opening a fresh ACP session whose reconstructed transcript exceeds `191,589` bytes
- **WHEN** `Step` runs against the ACP runtime
- **THEN** `antigravity` delivers the historical prefix in `<= 191,589`-byte ACP `Prompt` chunks without tools enabled and sends the final prompt carrying the owner's latest message with tools enabled so zero bytes are truncated

### Requirement: Silent autonomous turns do not evict kept conversation turns
When selecting turns to summarise before `DUQ_CONTEXT_KEEP_TURNS`, `internal/agent` SHALL exclude silent autonomous turns (`autonomous && answer.withheld && !requestedApproval`) from the `KeepTurns` count (`trimKeptTurns`) so background checks do not push owner conversation turns out of the kept window, falling back to `turns[:len(turns)-keep]` only when silent turns themselves exceed one engine request.

#### Scenario: Pipeline: Silent autonomous turns preserve kept turns in compaction
- **GIVEN** an agent with `KeepTurns: 2`, three answered owner turns, and two silent autonomous turns
- **WHEN** compaction runs via `trimKeptTurns`
- **THEN** the two latest owner turns stay outside the summarised prefix

### Requirement: Observation masking prunes historical tool outputs while preserving recent turns and journal fidelity
In `state.request`, `internal/agent` SHALL keep `ToolResponse` payloads verbatim on the current open turn and the latest `2` completed non-silent turns (`DefaultObservationKeepTurns = 2`), and SHALL mask `ToolResponse` payloads exceeding `512` UTF-8 bytes on older kept turns with a valid UTF-8 prefix and byte-count pointer (`… [observation masked (<bytes> bytes); full output in journal]`), leaving full outputs intact in `events` (`A-6`).

#### Scenario: Pipeline: Observation masking prunes older tool outputs while keeping recent turns verbatim
- **GIVEN** an agent with `KeepTurns: 5` and four completed turns each holding a `4,000`-byte `ToolResponse`
- **WHEN** the owner sends a fifth message
- **THEN** the engine request carries the `4,000`-byte `ToolResponse` payloads of the latest two completed turns verbatim, masks the `ToolResponse` payloads of the two older turns with `… [observation masked (4000 bytes); full output in journal]`, and preserves all four full `4,000`-byte outputs in `events`

### Requirement: Asynchronous background watermark compaction on CheapEngine outside live turns
`agent.Parts` SHALL accept optional `CompactEngine` (`Engines[models.Cheap]`, defaulting to `Parts.Engine`) and `CompactWatermark` (`75%` of `RequestBytes` on `cmd/duq`). When the turn queue becomes idle (`ledger.next() == nil`) and the main session exceeds `CompactWatermark` with summarisable turns before `KeepTurns`, `internal/agent` SHALL compact them on `CompactEngine` and append `context.compacted` outside live user turns.

#### Scenario: Pipeline: Idle watermark compaction summarizes on CheapEngine after turn delivery without blocking live turns
- **GIVEN** an agent configured with `Engine`, a distinct `CompactEngine`, `Fits` (`100%`), and `CompactWatermark` (`75%`), whose delivered turns cross `CompactWatermark` while remaining under `Fits`
- **WHEN** the turn finishes delivery and the owner subsequently sends a follow-up message
- **THEN** `CompactEngine` runs the summarising call during idle post-delivery and appends `context.compacted` before the follow-up arrives, and the follow-up message is answered directly by `Engine` in a single `Step` without synchronous pre-turn compaction
