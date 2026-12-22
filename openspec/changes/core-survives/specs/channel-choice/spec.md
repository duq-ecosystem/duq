## MODIFIED Requirements

### Requirement: The port Channel
`internal/channel` SHALL declare the port `Channel`: its name; `Receive`, which hands every arrival to the
application's callback until the context ends; and `Send`, which posts one message of a text to an address: the
message numbered `part`, from zero, of the messages the platform shows the text as, and reports whether the text
has a later one; a part that is not a message of the text is an error that names the part and the count, and
nothing is posted. `Receive` confirms a message to the platform only after `accept` returned nil, ends with
`accept`'s error, and returns nil when `ctx` ends.

#### Scenario: Pipeline: A press the application did not accept is not confirmed to the platform
- **GIVEN** a channel whose `accept` returns an error for a press
- **WHEN** `Receive` hands the press over
- **THEN** `Receive` ends with that error, and the press is neither acknowledged nor confirmed

#### Scenario: Pipeline: A text of two messages is sent one message a call
- **GIVEN** a Telegram channel talking to a transport of the test, and a text of forty lines of 1000 letters `a`
- **WHEN** `Send` is called with the part `0` and then with the part `1`
- **THEN** each call posts one `sendRichMessage`, the first reports a later message and the second none, and the
  Markdown of the two messages joined is the text

#### Scenario: Pipeline: A part outside the text is an error
- **GIVEN** a Telegram channel talking to a transport of the test, and a text of one message
- **WHEN** `Send` is called with the part `1`, or with the part `-1`
- **THEN** it returns an error that names the part and the count of messages, and posts nothing

### Requirement: The value Inbound
`internal/channel` SHALL declare `Inbound`, what arrives from a channel. Its identifier is the platform's own
identifier of the message or of the press, unique within the channel for good, never a number of the delivery.
`Command` is the name of the command the message begins with, without the slash and the bot's name, cut by the
adapter as its platform marks it; `Words` are the words after it. `Press` is an `ApprovalPress` or a `ChoicePress`,
chosen where the adapter builds the value, and nil for a message of text.

#### Scenario: Pipeline: The adapter cuts a command's name and its words
- **WHEN** the platform delivers `/engine@duq_bot native` marked as a command
- **THEN** the channel hands over `Command` `engine` and `Words` `native`

#### Scenario: Pipeline: A press is handed over under the identifier of its callback query
- **WHEN** `Receive` takes update `55`, a private `callback_query` with the identifier `q9` pressing `Approve` on
  `7-1`
- **THEN** it hands over an `Inbound` whose identifier is `press/q9`

### Requirement: The port Approvals
`internal/channel` SHALL declare the port `Approvals`: `SendApproval` sends a card (`ApprovalCard`: the approval's
identifier, the tool, its description and its arguments) and returns the identifier of the message it is;
`ResolveApproval` removes the buttons of that message, and returns nil for a card whose buttons are already
removed. A press arrives as an `ApprovalPress`, the identifier and whether it was approved. An approval's
identifier holds no `:`; an adapter may rely on it. The words on the two buttons are the adapter's. The port names
no outcome of a decision.

#### Scenario: Pipeline: A card resolved twice is resolved
- **GIVEN** a card whose buttons the platform has already removed
- **WHEN** `ResolveApproval` is called for it
- **THEN** it returns nil
