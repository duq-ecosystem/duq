## ADDED Requirements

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
