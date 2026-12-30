## MODIFIED Requirements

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

## ADDED Requirements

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
