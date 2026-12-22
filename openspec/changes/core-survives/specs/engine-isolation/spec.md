## MODIFIED Requirements

### Requirement: No text is decided once

A reply without tool parts whose answer has no text but white space SHALL fail its turn with
`the engine returned no text.`, decided by the application for every engine. A reply that holds tool parts and no
text but white space SHALL send the owner nothing: its turn ends with `answer.withheld`, and only the cards of the
calls it gated are shown.

#### Scenario: Pipeline: An answer of white space fails the turn

- **WHEN** an engine's reply to a step without tool parts has the text of a line break and spaces
- **THEN** the turn fails with `the engine returned no text.`, and nothing is sent as an answer

#### Scenario: Pipeline: A reply of tool calls without text sends only the card

- **GIVEN** an agent with a tool `delete_note` (`Consequences` true)
- **WHEN** the owner sends a message, and the engine's reply holds the call of `delete_note` and no text
- **THEN** the channel is sent no text, the card of `delete_note` is shown, and the turn's journal holds
  `model.replied`, `approval.requested`, `turn.finished` without an error, `answer.withheld` and `approval.shown`

#### Scenario: A turn the model ends with a tool call and no words shows only the card

- **GIVEN** the production installation
- **WHEN** the owner asks Duq to call a tool with consequences and to write nothing else
- **THEN** the owner receives the card with `Approve` and `Reject` and no other message, and the turn's row before
  `approval.shown` is `answer.withheld`

#### Scenario: The owner is answered on the runtime's service

- **WHEN** the new version is deployed and the owner sends a message
- **THEN** Duq answers
