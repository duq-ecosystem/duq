## MODIFIED Requirements

### Requirement: Turns run one at a time, and no send stops the core
At most one `Default` turn SHALL be running at any moment. `start` SHALL buffer `t.messages`, `joined` SHALL append to the target turn's `t.messages`, and `reply` (or `finish` on failure) SHALL flush `t.messages` atomically into `s.context` so concurrent `kind="talk"` completions preserve completion-time chronology. `summarising` and `compact` SHALL slice `s.context` in slice order (`lastIdxOf(d.Through)+1`).

#### Scenario: Second message waits for the first
- **GIVEN** a running core
- **WHEN** the owner sends a message whose answer takes the model a while, and then `second`, which comes after the
  model has read all it reads in that turn and before the answer arrives
- **THEN** the `turn.started` of `second` follows the `turn.finished` of the first message in the journal
- **AND** the owner receives the answer to the first message and then the answer to `second`, in that order

#### Scenario: Pipeline: An answer the journal holds unsent is sent at the start
- **GIVEN** a journal with a finished turn of the owner's `one` without `answer.delivered`
- **WHEN** the agent starts and runs, and the owner then sends `two`
- **THEN** the channel is sent the answer to `one` and then the answer to `two`, and the journal holds one
  `answer.delivered` of each

#### Scenario: Pipeline: Concurrent talk turn preserves completion-time chronology and safe compaction
- **GIVEN** a `Default` turn in flight while a `kind="talk"` turn commits via `CommitTalk`
- **WHEN** the `Default` turn finishes and `compact` runs through the `talk` turn
- **THEN** `s.context` holds the `talk` exchange before the `Default` exchange in completion order, and `compact` removes only entries up to the compacted index without dropping later turns
