## ADDED Requirements

### Requirement: Every user has a default channel
Every user SHALL have a default channel, the channel Duq reaches the person through when it writes first, kept in
`users.default_channel`. The first pairing of the owner SHALL make the channel of that pairing the owner's default
channel; a later pairing of the owner, in the same or another channel, SHALL leave it. The `identity` port SHALL return
it with the user from `Resolve` and `Owner`. Users that exist when the column is added SHALL get the channel of their
earliest account.

#### Scenario: Pipeline: The first pairing makes its channel the default
- **GIVEN** a database without an owner
- **WHEN** the owner is paired in the channel `telegram`
- **THEN** `Owner` returns the owner with the default channel `telegram`

#### Scenario: Pipeline: A pairing in another channel keeps the default
- **GIVEN** an owner paired in `telegram`
- **WHEN** the owner is paired in the channel `other`
- **THEN** `Owner` returns the owner with the default channel `telegram` and accounts in `other` and `telegram`

#### Scenario: The production owner's default channel is Telegram
- **GIVEN** the production installation with its owner paired in Telegram before this change
- **WHEN** this change is deployed
- **THEN** the one row of `users` with `owner = true` has `default_channel = 'telegram'`
