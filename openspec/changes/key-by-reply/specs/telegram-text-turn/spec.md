## ADDED Requirements

### Requirement: Duq asks a question that waits for a reply

The Telegram adapter SHALL send a question as a message with `force_reply`, and SHALL hand an inbound message that
answers a message to the core with the identifier of the message it answers.

#### Scenario: A question opens its reply
- **GIVEN** the production installation and a connector that waits for a key
- **WHEN** Duq asks for the key
- **THEN** the owner's Telegram opens the reply to Duq's message by itself
