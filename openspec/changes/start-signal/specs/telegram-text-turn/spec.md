## MODIFIED Requirements

### Requirement: Owner text gets an answer
The core SHALL receive Telegram updates by long polling (`getUpdates`). For every text message of the owner in the
owner's private chat, except the start signal that `start-signal` states, it SHALL run one turn on its engine and send
the model's answer to that chat with `sendRichMessage`, as the blocks `live-answer` makes of the text and the entities
`formatted-answers` makes of it.

#### Scenario: Owner text gets an answer
- **GIVEN** a running core
- **WHEN** the owner sends `hello`
- **THEN** the owner's chat receives one rich message with the model's answer
