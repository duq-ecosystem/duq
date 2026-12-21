## MODIFIED Requirements

### Requirement: Owner text gets an answer
The core SHALL receive Telegram updates by long polling (`getUpdates`). For every text message of the owner in the
owner's private chat, except the start signal that `start-signal` states, it SHALL run one turn on its engine and send
the model's answer to that chat with `sendRichMessage`, as the blocks `formatted-answers` makes of it.

#### Scenario: Owner text gets an answer
- **GIVEN** a running core
- **WHEN** the owner sends `hello`
- **THEN** the owner's chat receives one rich message with the model's answer

### Requirement: A split keeps the formatting
A mark or a block of a formatted answer that a split falls in SHALL be sent as a mark or a block of the same kind
over its part in each message, so the formatting of both messages is the formatting of the answer.

#### Scenario: A code block cut by a split is a code block in both messages
- **WHEN** the model's answer is a fenced code block of forty lines of 1000 letters `a` each
- **THEN** the owner receives two messages, each one code block, whose lines together are the forty lines

#### Scenario: A bold line cut by a split is bold in both messages
- **WHEN** the model's answer is `**`, 40000 letters `a` and `**` on one line
- **THEN** the owner receives two messages, the first 32768 letters `a` and the second 7232, each bold as a whole

### Requirement: A long approval card is sent in parts
An approval card SHALL be sent with `sendRichMessage`: the tool's name bold, its description under it, its arguments
a pre-formatted block. A card whose text is longer than one rich message SHALL be sent whole as several messages, cut
by the rule a long answer is cut by, with the `Approve` and `Reject` buttons under the last message only. The channel
SHALL return the identifier of that last message.

#### Scenario: Pipeline: A card longer than one message is sent in parts with the buttons under the last
- **GIVEN** a Telegram channel talking to a round-tripper transport, and a card for approval `7-1` whose arguments are
  40 lines of 1000 characters
- **WHEN** `SendApproval` is called with that card
- **THEN** it posts two rich messages, each of at most 32768 UTF-16 code units, whose texts joined are the whole card;
  the first has no buttons, the second has `Approve` (`ap:7-1:1`) and `Reject` (`ap:7-1:0`); and it returns the
  identifier of the second message
