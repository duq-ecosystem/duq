## MODIFIED Requirements

### Requirement: Accepted updates are stored before they are confirmed
The core SHALL append each accepted message to the journal, with the origin `telegram:<update id>`, and SHALL confirm
the update to Telegram, by asking for the next offset, only after the journal has stored it. An update that Telegram
delivers again SHALL NOT create a second turn.

#### Scenario: Redelivered update is answered once
- **GIVEN** a running core
- **WHEN** Telegram delivers the same update, a text `hello` of the owner, in two `getUpdates` answers
- **THEN** the owner receives exactly one answer, and the journal holds one `input.received` with the origin of that
  update

#### Scenario: Update received before a stop is answered after the start
- **GIVEN** a running core whose engine is working on a turn of the owner's text `first`, and the owner's later text
  `hello` already in the journal
- **WHEN** the core is stopped and started again
- **THEN** the owner receives the answer to `first` and then the answer to `hello`, each once, and no
  `Turn failed` message

## REMOVED Requirements

### Requirement: A core restart fails the running turn
**Reason**: the project owner decided that a turn interrupted by a restart is run again; the owner is no longer sent
`Turn failed: the core restarted.`.
**Migration**: none; `A core restart runs the interrupted turn again` takes its place.

## ADDED Requirements

### Requirement: A core restart runs the interrupted turn again`

## MODIFIED Requirements

### Requirement: A core restart runs the interrupted turn again
A turn that was running when the core stopped SHALL be run again after the core starts: the owner SHALL receive the
answer to its message, once, and no message that the turn failed. The turn run again SHALL start a new engine session
from the context of the journal. Later turns SHALL run normally.

#### Scenario: Core restart runs the interrupted turn again
- **GIVEN** the owner has sent `first` and the engine is working on its turn
- **WHEN** the core is stopped and started again, and then the owner sends `second`
- **THEN** the owner receives the answer to `first` and then the answer to `second`, each once
- **AND** the journal holds one `turn.started` and one `turn.finished` without an error for the turn of `first`

#### Scenario: Pipeline: an interrupted turn is open and not finished after the start
- **GIVEN** a journal that holds an `input.received` and its `turn.started`, without `turn.finished`
- **WHEN** the core starts
- **THEN** the start appends nothing for that turn, the turn is the first open turn, started and not finished, and the
  engine session is empty
