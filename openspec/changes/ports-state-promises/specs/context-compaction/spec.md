## ADDED Requirements

### Requirement: A compaction that keeps as many turns as came before summarises all of them
When the turns that started before the current one are exactly `DUQ_CONTEXT_KEEP_TURNS`, no turn is older than the
kept ones: the summarising call SHALL carry every one of them, as it does when they are fewer.

#### Scenario: Pipeline: A compaction that keeps as many turns as came before summarises all of them
- **GIVEN** an agent with two kept turns whose context reaches the limit with its second turn
- **WHEN** the owner sends a third message
- **THEN** the summarising call carries the messages of the first and the second turn, then the instruction of Duq,
  and `context.compacted` names the second turn as the latest summarised
