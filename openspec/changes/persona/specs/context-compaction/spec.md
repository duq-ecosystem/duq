## MODIFIED Requirements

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
