## MODIFIED Requirements

### Requirement: The engine cannot act on the machine
The engine runtime SHALL be started without its built-in tools and configured to ask permission for any built-in tool
that remains; the adapter SHALL reject every built-in tool request and allow only Duq's MCP bridge (`duq`), whose calls
pass through the approval gate. A turn ending without text after a built-in tool rejection SHALL fail with
`the model tried to use a tool; tools are not available yet.`

#### Scenario: Tool permission is rejected
- **WHEN** the runtime asks permission to use a built-in tool during the turn of the owner's message, the turn ends
  without text, and then the owner sends `second`
- **THEN** the owner receives `Turn failed: the model tried to use a tool; tools are not available yet.` and then the
  answer to `second`

### Requirement: A private text is served when it is the owner's
The core SHALL ignore updates other than private messages and private approval `callback_query` presses. Through
`identity`, the owner's texts and approval presses SHALL be served (`callback_query` acknowledged after acceptance); a
stranger's text SHALL get `This is a private assistant. It does not talk to strangers.` unstored, a stranger's callback
SHALL be ignored unstored, and a textless message SHALL get `Only text messages are supported.`.

#### Scenario: Message of a stranger gets the stranger's reply
- **WHEN** a user who is not the owner sends the text `hello` to the bot in a private chat, and then the owner sends
  `second`
- **THEN** the stranger receives `This is a private assistant. It does not talk to strangers.` and nothing else
- **AND** the owner receives exactly one answer, to `second`, and the journal holds no `input.received` of `hello`

#### Scenario: Pipeline: Message of a stranger is not kept
- **GIVEN** a core whose owner is known in `telegram` as `4242`, and a Telegram channel whose sends fail
- **WHEN** the channel hands over the text `hello` of the sender `41`
- **THEN** handing it over fails with the error of sending the stranger's reply, and the journal holds nothing

#### Scenario: Owner message in a group is ignored
- **WHEN** the owner sends the text `hello` in a group chat, and then sends `second` in the private chat
- **THEN** the group receives nothing, and the owner receives exactly one answer, to `second`

#### Scenario: Owner photo gets the fixed reply
- **WHEN** the owner sends a photo without text in the private chat
- **THEN** the owner receives `Only text messages are supported.` and the journal holds no turn of it

#### Scenario: Unsent fixed reply leaves the update unconfirmed
- **GIVEN** a Telegram channel whose sends fail
- **WHEN** it takes a message without text in a private chat
- **THEN** taking the update fails with the error of the send, so that its offset is not confirmed

#### Scenario: Pipeline: Telegram channel sends an approval card, receives the button callback and clears the buttons
- **GIVEN** a Telegram channel talking to a round-tripper transport
- **WHEN** `SendApproval` is called for approval `7-1`, `Receive` takes a private `callback_query` pressing `Approve` on
  `7-1`, and `ResolveApproval` marks the message `approved`
- **THEN** `SendApproval` posts a message with inline buttons `Approve` (`ap:7-1:1`) and `Reject` (`ap:7-1:0`),
  `Receive` hands an `Inbound` with `Approval: {ID: "7-1", Approved: true}` to `accept` and calls `answerCallbackQuery`
  only after `accept` returns nil, and `ResolveApproval` edits the message removing the inline keyboard
