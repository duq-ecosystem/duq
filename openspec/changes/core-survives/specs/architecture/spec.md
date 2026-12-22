## REMOVED Requirements

### Requirement: Every kind of an input has every part in its one entry
**Reason**: it states no behaviour: it pins a table of functions inside `internal/agent`, and its scenario is a
program that does not build. The three kinds of input are told apart by a `switch` in each of the few places that
differ, in half the lines.
**Migration**: none. What each kind of input does is stated by `input-types`, `version-greeting` and
`owner-approval`, whose scenarios stay.

## MODIFIED Requirements

### Requirement: The port journal
`journal.Journal` SHALL have `Append`, which adds events in order, all or none, and returns `journal.ErrDuplicate`
when the journal holds an event's `Origin`; and `Read`, which returns the events with `Seq` above a given one, in
order. An `Event` SHALL hold its sequence, its turn, its type, its origin and its JSON data, and no time: nothing
reads one. The journal assigns `Seq`.

#### Scenario: Pipeline: An append with a held origin adds none of its events
- **GIVEN** a journal that holds an `input.received` with the origin `o`
- **WHEN** one append carries an event without an origin and an `input.received` with the origin `o`
- **THEN** it returns `journal.ErrDuplicate`, and the journal holds what it held

### Requirement: What architecture stores
The journal SHALL be the table `events`, the one store of the conversation: rows are appended, never changed, never
deleted, and every other view of the conversation is derived from it. `seq` orders the events; `turn` names the
`input.received` of a turn and is null on it; `origin` is set on an `input.received` only and is unique; `data` holds
the event's JSON as the core wrote it, in a column of the type `json`. The capability SHALL keep no secret.

#### Scenario: Pipeline: The migrations create the table events
- **WHEN** the migrations are applied to an empty database
- **THEN** the database holds the table that `internal/migrations/0001_schema.sql` declares and
  `internal/migrations/0003_events_json.sql` changes:

```sql
CREATE TABLE events (
    seq        bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    turn       bigint      REFERENCES events (seq),
    type       text        NOT NULL,
    origin     text        UNIQUE,
    data       json        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
```
