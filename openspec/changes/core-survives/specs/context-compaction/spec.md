## MODIFIED Requirements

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
