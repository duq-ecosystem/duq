## MODIFIED Requirements

### Requirement: The owner's next message closes the open approvals as unanswered
Before the model call of a turn of the owner's message, the core SHALL close every open approval without running a
tool: remove the buttons of its card, and append `approval.decided` with the status `unanswered`.
The model SHALL be given, before that message and as a user message of its own, one line `[unanswered approval for
<tool> (<arguments>): the owner sent a new message without answering the confirmation prompt; the action did not
run]` per closed approval.

#### Scenario: Pipeline: Sending a new message clears the old card and tells the model the owner did not answer
- **GIVEN** an agent with an open shown approval `1-1` for `delete_note` (`{"path":"old.md"}`)
- **WHEN** the owner sends the text `actually wait, what is inside old.md?` without pressing a button
- **THEN** the card's buttons are removed, `approval.decided` holds `"status": "unanswered"`,
  `delete_note` is called zero times, and the last two messages the model is given are the user message
  `[unanswered approval for delete_note ({"path":"old.md"}): the owner sent a new message without answering the confirmation prompt; the action did not run]`
  and the user message `actually wait, what is inside old.md?`

#### Scenario: Pipeline: Pressing Approve on a card closed by a later message never runs the tool
- **GIVEN** an approval `1-1` for `delete_note` that was closed as `unanswered` when the owner sent a new message
- **WHEN** the owner later taps `Approve` on the old card `1-1`
- **THEN** `delete_note` is called zero times, no model call runs, and the turn closes with `answer.withheld`
