## MODIFIED Requirements

### Requirement: A card whose buttons cannot be removed is still closed
When the removal of a card's buttons fails, for a press or for the owner's next message, the core SHALL log the
error `approval card not closed` and append `approval.decided` as if the buttons were removed: the decision is a
fact of the journal, and a press on a decided approval runs nothing. A card the owner deleted is such a card.

A removal that fails once the core stops SHALL NOT be logged: nothing is appended, and the core that starts closes
the card.

#### Scenario: Pipeline: A card that cannot be edited is closed by the owner's next message
- **GIVEN** an agent with an open shown approval `1-1`, and a channel whose `ResolveApproval` fails with the error
  `E`
- **WHEN** the owner sends a text
- **THEN** `Run` has not returned, the log holds one error `approval card not closed` with `E`, the journal holds
  `approval.decided` with the status `unanswered`, and the owner is sent the model's answer

#### Scenario: A card the owner deleted is closed by the next message
- **GIVEN** the production installation with a card shown to the owner and not answered
- **WHEN** the owner deletes the card's message in Telegram and then sends `hello`
- **THEN** the owner receives the answer to `hello`, the core's container was not restarted, and the journal holds
  `approval.decided` with the status `unanswered` for that card

#### Scenario: Pipeline: A card whose close the stop cut short is closed by the next core
- **GIVEN** an agent with an open shown approval `1-1`, on a channel whose `ResolveApproval` waits for the end of its
  context and returns its error
- **WHEN** the owner sends a text, the context of the run ends, and a second agent starts and runs on the same
  journal with a channel that removes the buttons
- **THEN** `Run` of the first returns nil, its log holds no line of the level `ERROR` and it leaves no
  `approval.decided`; the second removes the buttons, appends one `approval.decided` with the status `unanswered`, and
  the owner is sent the model's answer
