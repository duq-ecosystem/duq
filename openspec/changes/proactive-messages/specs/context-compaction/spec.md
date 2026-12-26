## ADDED Requirements

### Requirement: Silent autonomous turns do not evict kept conversation turns
When selecting turns to summarise before `DUQ_CONTEXT_KEEP_TURNS`, `internal/agent` SHALL exclude silent autonomous turns (`autonomous && answer.withheld && !requestedApproval`) from the `KeepTurns` count (`trimKeptTurns`) so background checks do not push owner conversation turns out of the kept window, falling back to `turns[:len(turns)-keep]` only when silent turns themselves exceed one engine request.

#### Scenario: Pipeline: Silent autonomous turns preserve kept turns in compaction
- **GIVEN** an agent with `KeepTurns: 2`, three answered owner turns, and two silent autonomous turns
- **WHEN** compaction runs via `trimKeptTurns`
- **THEN** the two latest owner turns stay outside the summarised prefix
