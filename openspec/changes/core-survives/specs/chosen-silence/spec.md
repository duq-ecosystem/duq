## MODIFIED Requirements

### Requirement: A normal answer and a failure are unchanged
An answer without the marker SHALL be sent as before. A failed turn SHALL still send `Turn failed: <cause>`; an
answer of the model with neither text nor a tool call SHALL remain a failure, never silence. A reply that holds tool
calls and no text is no failure and sends nothing, as `engine-isolation` states.

#### Scenario: A normal message gets a normal answer
- **GIVEN** a running core
- **WHEN** the owner sends `What is two plus two?`
- **THEN** the owner receives one message with the model's answer, and the journal ends that turn with
  `answer.delivered`

#### Scenario: An empty answer still fails the turn
- **WHEN** the engine returns an answer without text and without a tool call
- **THEN** the owner receives `Turn failed: the engine returned no text.`
