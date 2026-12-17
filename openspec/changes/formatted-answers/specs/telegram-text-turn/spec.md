## MODIFIED Requirements

### Requirement: Owner text gets an answer
The core SHALL receive Telegram updates by long polling (`getUpdates`). For every text message of the owner in the
owner's private chat it SHALL run one turn on its engine and send the model's answer to that chat with
`sendMessage`, as the text and the entities `formatted-answers` makes of it, without `parse_mode`.

#### Scenario: Owner text gets an answer
- **GIVEN** a running core
- **WHEN** the owner sends `hello`
- **THEN** the owner's chat receives one message with the model's answer, sent with its entities and without
  `parse_mode`

### Requirement: Long answers are split
A formatted answer whose text is longer than 4096 UTF-16 code units SHALL be sent as consecutive messages of at most
4096 units each. A split falls after the last line break inside the limit; when there is none, at the limit, never
inside a surrogate pair. The concatenation of the messages' texts equals the formatted answer's text.

#### Scenario: Long answer is split at a line break
- **WHEN** the model's answer is six lines of 1000 letters `a` each
- **THEN** the owner receives two messages whose texts concatenate to that answer
- **AND** the first text ends with a line break and has at most 4096 UTF-16 code units

#### Scenario: Long line is split at the limit
- **WHEN** the model's answer is one line of 4095 letters `a` followed by the character `😀` and the letter `b`
- **THEN** the owner receives two messages: the first is the 4095 letters, and the second is `😀b`

## ADDED Requirements

### Requirement: A split keeps the formatting
An entity of a formatted answer that a split falls in SHALL be sent as one entity of the same kind over its part in
each message, so the formatting of both messages is the formatting of the answer.

#### Scenario: A code block cut by a split is a code block in both messages
- **WHEN** the model's answer is a fenced code block of six lines of 1000 letters `a` each
- **THEN** the owner receives two messages, each one code block, whose lines together are the six lines

#### Scenario: A bold line cut by a split is bold in both messages
- **WHEN** the model's answer is `**`, 5000 letters `a` and `**` on one line
- **THEN** the owner receives two messages, the first 4096 letters `a` and the second 904, each bold as a whole
