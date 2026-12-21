## ADDED Requirements

### Requirement: A private message is served when it is the owner's
The core SHALL ignore updates other than private messages and private approval `callback_query` presses. Through
`identity`, the owner's texts and approval presses SHALL be served (`callback_query` acknowledged after acceptance); a
stranger's message SHALL get `This is a private assistant. It does not talk to strangers.` unstored, and a stranger's
callback SHALL be ignored unstored.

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
- **GIVEN** a channel whose sends fail
- **WHEN** it hands over the owner's message without text
- **THEN** handing it over fails with the error of sending the fixed reply, so that the update is not confirmed

#### Scenario: Pipeline: Telegram channel sends an approval card, receives the button callback and clears the buttons
- **GIVEN** a Telegram channel talking to a round-tripper transport
- **WHEN** `SendApproval` is called for approval `7-1`, `Receive` takes a private `callback_query` pressing `Approve` on
  `7-1`, and `ResolveApproval` marks the message `approved`
- **THEN** `SendApproval` posts a message with inline buttons `Approve` (`ap:7-1:1`) and `Reject` (`ap:7-1:0`),
  `Receive` hands an `Inbound` with `Approval: {ID: "7-1", Approved: true}` to `accept` and calls `answerCallbackQuery`
  only after `accept` returns nil, and `ResolveApproval` edits the message removing the inline keyboard

### Requirement: A textless message is answered after the owner check

A channel SHALL hand a private message without text to the application with an empty text. The application SHALL
answer it `Only text messages are supported.` when its sender is the owner, and with the stranger's reply otherwise,
and SHALL store nothing of it.

#### Scenario: Pipeline: A stranger's textless message gets the stranger's reply

- **WHEN** a sender who is not the owner hands over a message without text
- **THEN** the sender is sent `This is a private assistant. It does not talk to strangers.`, and the journal holds
  nothing

#### Scenario: Pipeline: The owner's textless message gets the fixed reply

- **WHEN** the owner hands over a message without text
- **THEN** the owner is sent `Only text messages are supported.`, and the journal holds nothing

#### Scenario: The owner's photo is answered by the fixed reply as before

- **WHEN** the owner sends a photo without text in the private chat, and then `second`
- **THEN** the owner receives `Only text messages are supported.`, and then exactly one answer, to `second`

## REMOVED Requirements

### Requirement: A private text is served when it is the owner's

**Reason**: it gave the fixed reply to any sender, before the owner check.

**Migration**: the requirement `A private message is served when it is the owner's` keeps its scenarios.
