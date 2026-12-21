## MODIFIED Requirements

### Requirement: Long answers are split
A text whose Markdown is longer than 32768 UTF-16 code units, the limit of a rich message's text, SHALL be sent as
consecutive rich messages of at most 32768 units each. A cut falls after the last line break inside the limit; when
there is none, at the limit, never inside a surrogate pair. The concatenation of the messages' Markdown equals the
text, but for the fences a split keeps a code block by.

#### Scenario: Long answer is split at a line break
- **WHEN** the model's answer is forty lines of 1000 letters `a` each
- **THEN** the owner receives two messages whose texts concatenate to that answer
- **AND** the first text ends with a line break and has at most 32768 UTF-16 code units

#### Scenario: Long line is split at the limit
- **WHEN** the model's answer is one line of 32767 letters `a` followed by the character `😀` and the letter `b`
- **THEN** the owner receives two messages: the first is the 32767 letters, and the second is `😀b`

### Requirement: A long approval card is sent in parts
An approval card SHALL be sent with `sendRichMessage` as blocks, so that nothing of it is parsed: the tool's name
bold, its description under it, its arguments a pre-formatted block. A card whose arguments are longer than one rich
message SHALL be sent whole as several messages, the arguments cut by the rule a long answer is cut by, each part a
pre-formatted block, with the `Approve` and `Reject` buttons under the last message only. The channel SHALL return
the identifier of that last message.

#### Scenario: Pipeline: A card longer than one message is sent in parts with the buttons under the last
- **GIVEN** a Telegram channel talking to a round-tripper transport, and a card for approval `7-1` whose arguments are
  40 lines of 1000 characters
- **WHEN** `SendApproval` is called with that card
- **THEN** it posts two rich messages, each of at most 32768 UTF-16 code units, whose texts joined are the whole card;
  the first has no buttons, the second has `Approve` (`ap:7-1:1`) and `Reject` (`ap:7-1:0`); and it returns the
  identifier of the second message

## ADDED Requirements

### Requirement: A split keeps a code block
A fenced code block that a cut falls in SHALL be closed by its fence at the end of the message and opened again, with
its language, at the start of the next, both within the limit. A mark of another kind that a cut falls in is not
carried over.

#### Scenario: A code block cut by a split is a code block in both messages
- **WHEN** the model's answer is a fenced code block of forty lines of 1000 letters `a` each
- **THEN** the owner receives two messages, each one code block, whose lines together are the forty lines

## REMOVED Requirements

### Requirement: A split keeps the formatting
**Reason**: a text is cut as text; only a fenced code block is carried over a cut.
**Migration**: the requirement `A split keeps a code block` takes its place.
