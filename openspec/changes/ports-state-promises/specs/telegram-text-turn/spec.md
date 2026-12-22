## ADDED Requirements

### Requirement: A finished turn whose answer was not sent keeps the session at a start
A start SHALL drop the engine session only for a turn that was running when the core stopped. A turn the journal
holds finished, whose answer was not yet sent, SHALL leave the session as its `model.replied` names it: its answer
is sent, and the next turn's model call names that session.

#### Scenario: Pipeline: A start on a finished turn whose answer was not sent keeps the session
- **GIVEN** a journal that holds the turn of `first` with its `turn.started`, a `model.replied` of the answer `one`
  in the session `kept`, its `turn.finished`, and no event of its answer
- **WHEN** the agent starts and the owner sends `second`
- **THEN** the owner is sent `one` and then the answer to `second`, and the engine is called once, in the session
  `kept`, with `first`, `one` and `second`
