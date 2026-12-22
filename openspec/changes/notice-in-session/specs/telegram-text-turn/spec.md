## MODIFIED Requirements

### Requirement: An answer that cannot be sent is told to the model
When the send of a turn's outcome fails while the core runs, the core SHALL log the error `answer not delivered`
and append `answer.undelivered` with the error's text, which closes the turn. The next model call SHALL carry,
after that turn's messages and in the engine session of the latest `model.replied`, the user message
`[undelivered answer: <k> of its messages reached the owner before the send failed: <error>]`. A send cut short
by the core's stop appends nothing.

#### Scenario: Pipeline: An answer that cannot be sent closes its turn and the next turn runs
- **GIVEN** an agent whose channel fails the send of the answer to the owner's `one` with the error `E`, and sends
  after it succeed
- **WHEN** the owner sends `one` and then `two`
- **THEN** `Run` has not returned, the journal holds `answer.undelivered` with `{"error":"E"}` for the turn of `one`
  and no `answer.delivered` of it, the log holds one error `answer not delivered`, and the owner is sent the answer
  to `two`

#### Scenario: Pipeline: The model is told of the answer that was not delivered
- **GIVEN** a journal whose turn of `one` ends with `answer.undelivered` holding the error `E`, and whose latest
  `model.replied` names the session `s1`
- **WHEN** the owner sends `two`
- **THEN** the engine is called with the session `s1` and messages that hold, after the assistant's answer to `one`,
  the user message `[undelivered answer: 0 of its messages reached the owner before the send failed: E]` and then
  `two`

#### Scenario: Pipeline: A send cut short by the stop leaves the turn to the next start
- **GIVEN** an agent whose channel holds the send of an answer
- **WHEN** the context of `Run` ends and the send returns the context's error
- **THEN** `Run` returns nil, and the journal holds neither `answer.delivered` nor `answer.undelivered` of that turn
