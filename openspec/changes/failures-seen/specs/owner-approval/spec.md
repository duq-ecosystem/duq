## MODIFIED Requirements

### Requirement: A card whose buttons cannot be removed is still closed
When removing a card's buttons fails while the core runs, the core SHALL log `approval card not closed`, append
`fault.noted` (`the removal of the buttons of the card of <tool>`) and `approval.decided` in one `Append`, and keep
running. A removal cut short by the core's stop SHALL NOT be logged or noted.

#### Scenario: Pipeline: A card that cannot be edited is closed by the owner's next message
- **GIVEN** an agent with an open shown approval `1-1` for `delete_note`, and a channel whose `ResolveApproval` fails
  with the error `E`
- **WHEN** the owner sends a text `hello`
- **THEN** `Run` has not returned, the log holds one error `approval card not closed` with `E`, the journal holds
  `fault.noted` (`the removal of the buttons of the card of delete_note`) and `approval.decided` (`unanswered`), the
  engine call for `hello` holds `[failed: the removal of the buttons of the card of delete_note: "E"]`, and no extra
  failure turn starts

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

### Requirement: A card that cannot be shown closes its approval
When sending a card fails while the core runs, the core SHALL log `approval card not shown` and append
`approval.decided` (`status: unshown`, `error`). The next model call SHALL carry `[unshown approval for <tool>
(<arguments>): the confirmation prompt could not be shown to the owner: "<error>"; the action did not run]` in the
latest `model.replied` session. If no turn is open after it, a failure turn SHALL start.

#### Scenario: Pipeline: A card that cannot be sent is closed as unshown and told to the model
- **GIVEN** an agent whose model calls `delete_note` (`Consequences` true) with `{"path":"old.md"}` in a reply that
  names the session `s1`, and a channel whose `SendApproval` fails once with the error `E`
- **WHEN** the owner sends `one`
- **THEN** `Run` has not returned, `delete_note` is called zero times, the journal holds `approval.decided` with
  `{"id":"1-1","status":"unshown","error":"E"}` and no `approval.shown`, and the engine is called again with the
  session `s1` and `[unshown approval for delete_note ({"path":"old.md"}): the confirmation prompt could not be shown to the owner: "E"; the action did not run]`
