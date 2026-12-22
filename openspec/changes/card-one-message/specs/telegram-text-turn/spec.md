## REMOVED Requirements

### Requirement: A long approval card is sent in parts
**Reason**: A card cut into several messages is the defect: a confirmation card says what will be done and has two
buttons, and it is not a dump of the arguments. A card of several messages that failed part-way left messages
without buttons in the chat.
**Migration**: `An approval card is one message` holds what the owner reads on a card, and `Arguments that do not
fit a card are cut with a mark` what the owner reads of arguments longer than a message.

## ADDED Requirements

### Requirement: An approval card is one message
An approval card SHALL be one message, sent by one `sendRichMessage` as blocks, so that nothing of it is parsed: a
paragraph of the tool's name bold and its description under it, then its arguments in a pre-formatted block, with
the `Approve` and `Reject` buttons under the message. Arguments that fit the message SHALL be shown whole. The
channel SHALL return that message's identifier.

#### Scenario: Pipeline: A card whose arguments fit shows them whole
- **GIVEN** a Telegram channel talking to a transport of the test, and a card for approval `7-1` of `delete_note`
  with the description `Deletes a note permanently` and the arguments `{"path":"old.md"}`
- **WHEN** `SendApproval` is called with that card
- **THEN** it posts one `sendRichMessage` of two blocks, the paragraph of `delete_note` bold and `Deletes a note
  permanently` under it and the pre-formatted block `{"path":"old.md"}`, with `Approve` (`ap:7-1:1`) and `Reject`
  (`ap:7-1:0`), and returns the identifier of that message

#### Scenario: The owner reads a card of one message
- **GIVEN** the production installation after the deployment of this change
- **WHEN** the owner asks Duq for an action whose tool has consequences
- **THEN** the owner receives one message with the tool's name, its description, the arguments of the call and the
  buttons `Approve` and `Reject`, and pressing `Approve` runs the action once

### Requirement: Arguments that do not fit a card are cut with a mark
Arguments that do not fit a card SHALL be shown from their beginning up to what the message holds within 32768
UTF-16 code units, the limit an answer is cut by, never cut inside a surrogate pair. Such a card SHALL end with the
paragraph `Arguments cut to fit one message; characters not shown: <n>`, the characters after the cut. The name and
the description SHALL NOT be cut. The approved call runs with the whole frozen arguments.

#### Scenario: Pipeline: A card whose arguments do not fit is one message that says how much is not shown
- **GIVEN** a Telegram channel talking to a transport of the test, and a card for approval `7-1` of `write_note`
  with the description `Writes a note` whose arguments are 40 lines of 1000 letters `a`, 40040 characters
- **WHEN** `SendApproval` is called with that card
- **THEN** it posts one `sendRichMessage` of three blocks: the paragraph of the name and the description, the
  pre-formatted block of the first 32683 characters of the arguments, and the paragraph `Arguments cut to fit one
  message; characters not shown: 7357`; the message has `Approve` and `Reject`, and its identifier is returned

#### Scenario: Pipeline: A cut of a card's arguments never falls inside a surrogate pair
- **GIVEN** a card of `write_note` with the description `Writes a note` whose arguments are 20000 characters `🗑`,
  two UTF-16 code units each
- **WHEN** `SendApproval` is called with that card
- **THEN** it posts one `sendRichMessage` whose pre-formatted block holds the first 16341 characters and whose last
  paragraph is `Arguments cut to fit one message; characters not shown: 3659`

#### Scenario: Pipeline: A card whose description leaves no room shows no arguments
- **GIVEN** a card whose description is 32768 letters `a` and whose arguments are `{"path":"old.md"}`
- **WHEN** `SendApproval` is called with that card
- **THEN** it posts one `sendRichMessage` whose description is whole, whose pre-formatted block is empty and whose
  last paragraph is `Arguments cut to fit one message; characters not shown: 17`
