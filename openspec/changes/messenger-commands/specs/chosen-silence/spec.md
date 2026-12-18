## MODIFIED Requirements

### Requirement: Every input reaches the model, which may choose silence
Every input of the owner SHALL reach the model, every command of the messenger included, marked as `start-signal`
states. The system text of Duq SHALL tell the model that a message preceded by `[command /<name>]` was sent as a
command of the messenger, that when an input needs no answer it may reply with exactly `NO_REPLY` and nothing else,
that its owner then gets no message, and that the choice is its own for every input.

#### Scenario: A bare command reaches the model
- **GIVEN** a running core
- **WHEN** the owner sends `/stop`
- **THEN** the journal holds an `input.received` whose message text is `/stop`, followed by the `turn.started` and the
  `model.replied` of its turn

#### Scenario: The system text names the marker
- **WHEN** the core makes a model call of a turn
- **THEN** the system text of the call contains `NO_REPLY` and says that a reply of exactly it sends the owner no
  message

#### Scenario: The system text names the command's mark
- **WHEN** the core makes a model call of a turn
- **THEN** the system text of the call contains `[command /` and says that such a message was sent as a command of the
  messenger
