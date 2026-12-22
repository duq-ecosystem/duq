## MODIFIED Requirements

### Requirement: A card that cannot be shown closes its approval
When the send of a card fails while the core runs, the core SHALL log the error `approval card not shown` and
append `approval.decided` with the status `unshown` and the error's text; the tool does not run. The next model
call SHALL carry, in the engine session of the latest `model.replied`, the user message `[unshown approval for
<tool> (<arguments>): the confirmation prompt could not be shown to the owner: <error>; the action did not run]`.

#### Scenario: Pipeline: A card that cannot be sent is closed as unshown and told to the model
- **GIVEN** an agent whose model calls `delete_note` (`Consequences` true) with `{"path":"old.md"}` in a reply that
  names the session `s1`, and a channel whose `SendApproval` fails with the error `E`
- **WHEN** the owner sends `one` and then `two`
- **THEN** `Run` has not returned, `delete_note` is called zero times, the journal holds `approval.decided` with
  `{"id":"1-1","status":"unshown","error":"E"}` and no `approval.shown`, and the engine's call for `two` names the
  session `s1` and holds
  `[unshown approval for delete_note ({"path":"old.md"}): the confirmation prompt could not be shown to the owner: E; the action did not run]`
