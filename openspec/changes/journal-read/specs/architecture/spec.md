## MODIFIED Requirements

### Requirement: The port journal
`journal.Journal` SHALL have `Append` (all or none, `ErrDuplicate` on held `Origin`, context error if ended) and
`Read` (events with `Seq` above a given one, in order). `journal.Records` SHALL have `Turns(ctx, Query) ([]Turn, error)`
returning turns newest first, each holding its `Recorded` events (with UTC `At`) in ascending `Seq` order.

#### Scenario: Pipeline: An append with a held origin adds none of its events
- **GIVEN** a journal that holds an `input.received` with the origin `o`
- **WHEN** one append carries an event without an origin and an `input.received` with the origin `o`
- **THEN** it returns `journal.ErrDuplicate`, and the journal holds what it held

#### Scenario: Pipeline: An append in an ended context appends nothing and returns the context's error
- **GIVEN** an empty journal, in memory and in Postgres, and a context that was cancelled
- **WHEN** an `input.received` is appended in that context
- **THEN** `Append` returns an error that is `context.Canceled`, and the journal holds no event

#### Scenario: Pipeline: Turns returns turns newest first and by single turn
- **GIVEN** a journal in memory and in Postgres holding multiple turns with child events
- **WHEN** `Turns` is called with `Limit`, `Before`, `Until`, and `Turn`
- **THEN** it returns matching turns newest first with events in ascending `Seq` order and UTC timestamps, and returns
  empty for an unknown or non-turn `Turn`
