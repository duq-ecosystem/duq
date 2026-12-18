## MODIFIED Requirements

### Requirement: Accepted updates are stored before they are confirmed
The core SHALL append each accepted message to the journal, with the origin `telegram:<update id>`, and SHALL confirm
the update to Telegram, by asking for the next offset, only after the journal has stored it. An update that Telegram
delivers again SHALL NOT create a second turn.

#### Scenario: Redelivered update is answered once
- **GIVEN** a running core
- **WHEN** Telegram delivers the same update, a text `hello` of the owner, in two `getUpdates` answers
- **THEN** the owner receives exactly one answer, and the journal holds one `input.received` with the origin of that
  update

#### Scenario: Update received before a stop is answered after the start
- **GIVEN** a running core whose engine is working on a turn of the owner, and the owner's later text `hello` already
  in the journal
- **WHEN** the core is stopped and started again
- **THEN** the owner receives `Turn failed: the core restarted.` and then the answer to `hello`

### Requirement: A private text is served when it is the owner's
The core SHALL ignore an update that is not a message in a private chat. It SHALL resolve the sender of a private
text through the identity of Duq: the owner's text SHALL be served; anybody else's SHALL get
`This is a private assistant. It does not talk to strangers.` and SHALL NOT be stored. A private message without text
SHALL get `Only text messages are supported.`. An unsent reply SHALL leave the update unconfirmed and stop the core.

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
