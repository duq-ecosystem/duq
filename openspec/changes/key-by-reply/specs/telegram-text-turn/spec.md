## ADDED Requirements

### Requirement: Duq asks a question that waits for a reply

The Telegram adapter SHALL send a question as a message with `force_reply`, SHALL hand an inbound message that
answers a message to the core with the identifier of the message it answers, and SHALL remove a message of the
conversation when the core asks.

#### Scenario: A question opens its reply and the answer is removed
- **GIVEN** the production installation and a connector that waits for a key
- **WHEN** Duq asks for the key, and the owner answers that message
- **THEN** the owner's Telegram opened the reply to Duq's message by itself, and after the answer the owner's message
  is gone from the chat
