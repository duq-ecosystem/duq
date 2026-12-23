## MODIFIED Requirements

### Requirement: The journal is the queue of inputs
The core SHALL append an accepted input to the journal itself and SHALL confirm a channel's message only after the
journal has stored it. An input the journal holds SHALL be answered, also when the core stopped before it ran the
turn. Turns SHALL run one at a time, in the order of the journal; a message MAY be answered in the turn that runs when it
arrives (`message-joins-turn`). When the journal cannot store an input, the
handing over SHALL fail and the channel's message SHALL NOT be confirmed.

#### Scenario: A message accepted before a restart is answered
- **GIVEN** the production installation, whose owner has sent a message that is being answered
- **WHEN** the owner sends `Reply with the single word: pong`, and `docker compose restart duq` is run before its
  answer
- **THEN** the owner receives a message whose text contains `pong` once the core is healthy, and exactly one

#### Scenario: Pipeline: An input appended before a stop is answered after the start
- **GIVEN** a journal that holds one `input.received` of the kind `message` and nothing after it
- **WHEN** an agent starts on that journal
- **THEN** it runs that turn and delivers its answer once

#### Scenario: Pipeline: A journal that fails does not confirm the message
- **GIVEN** an agent whose journal fails every append
- **WHEN** its channel hands it the text `hello` of the owner
- **THEN** handing it over fails with the journal's error
