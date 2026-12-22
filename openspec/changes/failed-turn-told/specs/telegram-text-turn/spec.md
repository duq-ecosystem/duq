## MODIFIED Requirements

### Requirement: A failed turn stays in the context as it was answered
The context of every later model call SHALL hold, after the owner's message of a failed turn, the core's note as a
user message: `[the turn of the message above failed before it produced an answer: <error>. The owner was sent "Turn
failed: <error>" instead of an answer; no answer is owed for that message]`, and no `Turn failed: <error>` as a
message of the assistant. The model call after a failed turn SHALL NOT continue the engine session of the calls
before it: it starts one from the context.

#### Scenario: Message after a failed turn is answered
- **GIVEN** a turn of the owner's message `write a long story` that failed with the engine's time limit
- **WHEN** the owner sends `Reply with the one word: ok`
- **THEN** the owner is sent `ok`

#### Scenario: Session of a failed turn is not continued
- **GIVEN** an engine with sessions, and a turn of the owner's message that failed with the engine's time limit
- **WHEN** the owner sends the next message
- **THEN** the `model.replied` of that turn names another session than the `model.replied` before the failed turn

#### Scenario: Duq does not take a failed turn for an answer that was not delivered
- **GIVEN** the production installation, whose owner received `Turn failed: ` for a message
- **WHEN** the owner then asks Duq `What happened to my last message?`
- **THEN** the answer says that the turn failed and why, and does not say that an answer of Duq failed to send or
  did not reach the owner

#### Scenario: Pipeline: The context holds a failed turn as the core's note
- **GIVEN** an engine that answers `first`, fails `second` with `the model did not answer in time`, and answers `third`
- **WHEN** the owner sends the three messages
- **THEN** the third model call is given, in a new session, `first`, its answer, `second`, the user message `[the turn
  of the message above failed before it produced an answer: the model did not answer in time. The owner was sent
  "Turn failed: the model did not answer in time" instead of an answer; no answer is owed for that message]`, and
  `third`
