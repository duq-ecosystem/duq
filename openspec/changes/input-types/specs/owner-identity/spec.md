## MODIFIED Requirements

### Requirement: An input of the owner names the owner
The core SHALL resolve the sender of every inbound message of a channel before the message is appended to the journal. The
data of the `input.received` of a message of the owner SHALL hold the owner's identifier as `"user": "<uuid>"`.

#### Scenario: Pipeline: The input of the owner names the owner
- **GIVEN** a core whose owner is known in `telegram` as `4242`
- **WHEN** the channel hands over the text `hello` of the sender `4242`
- **THEN** the journal holds one `input.received` whose data holds the owner's identifier as `user`

#### Scenario: The owner's message is recorded with the owner
- **GIVEN** the production installation
- **WHEN** the owner sends `hello`
- **THEN** the `input.received` of that message holds `"user"` equal to the `id` of the one row of `users` with
  `owner = true`
