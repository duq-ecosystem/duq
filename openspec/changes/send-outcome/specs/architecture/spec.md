## MODIFIED Requirements

### Requirement: The port journal
`journal.Journal` SHALL have `Append`, which adds events in order, all or none, returns `journal.ErrDuplicate` when
the journal holds an event's `Origin`, and in a context that has ended adds nothing and returns the context's error;
and `Read`, which returns the events with `Seq` above a given one, in order. An `Event` SHALL hold its sequence, its
turn, its type, its origin and its JSON data, and no time: nothing reads one. The journal assigns `Seq`.

#### Scenario: Pipeline: An append with a held origin adds none of its events
- **GIVEN** a journal that holds an `input.received` with the origin `o`
- **WHEN** one append carries an event without an origin and an `input.received` with the origin `o`
- **THEN** it returns `journal.ErrDuplicate`, and the journal holds what it held

#### Scenario: Pipeline: An append in an ended context appends nothing and returns the context's error
- **GIVEN** an empty journal, in memory and in Postgres, and a context that was cancelled
- **WHEN** an `input.received` is appended in that context
- **THEN** `Append` returns an error that is `context.Canceled`, and the journal holds no event
