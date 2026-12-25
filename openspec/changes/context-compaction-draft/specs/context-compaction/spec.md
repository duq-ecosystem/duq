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
- **WHEN** each is asked whether a context fits whose text, as the adapter sends it, the system text included for
  `claude` and `native`, is its bound, and one byte more: for `antigravity` 191,589 bytes, for the two others 800
- **THEN** each answers that the first fits and the second does not
