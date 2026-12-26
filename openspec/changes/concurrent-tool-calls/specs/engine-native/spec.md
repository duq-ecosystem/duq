## REMOVED Requirements

### Requirement: The tool calls of a step reach the provider one at a time
**Reason**: Replaced by `The tool calls of a step run concurrently and record their parts in call order` so independent tool calls within one model round overlap in flight without losing deterministic part or approval ordering.
**Migration**: Implementations of `engine.Engine` attach `tools.WithCallIndex` to concurrent `Request.Tools.Call` invocations and record `Reply.Message` tool parts in call order; `approval.Gate.ForTurn` serializes concurrent `record` callbacks and `turns.answer` orders `approval.Pending` requests by `Order`.

## ADDED Requirements

### Requirement: The tool calls of a step run concurrently and record their parts in call order
`engine.Request.Tools` MAY be called concurrently by multiple tool calls of one step, each carrying its call index via `tools.WithCallIndex`. `Reply.Message` SHALL hold their tool-call and tool-response parts in call order, `approval.Pending` requests SHALL be recorded in that same call order without races, and `enginetest.Contract` SHALL require sibling tool calls of a round to run concurrently.

#### Scenario: Pipeline: A step's tool calls run concurrently and keep call order
- **GIVEN** a step whose first model call calls `read_note` twice, and a provider whose call requires both calls to be in flight concurrently before either returns
- **WHEN** the step runs on each implementation of the engine port, and when call 0 finishes after call 1
- **THEN** both calls run concurrently without error, `Reply.Message` holds each call followed by its response in the order the calls were made, and concurrent gated calls record `approval.Pending` items ordered by call index

#### Scenario: Concurrent tool calls of one answer run in parallel
- **GIVEN** the production installation with two tools that the model calls together in one round
- **WHEN** the owner asks a question that triggers both tool calls in one model round
- **THEN** both tools execute concurrently during the round, their parts are recorded in `model.replied` in call order, and the owner receives the final answer
