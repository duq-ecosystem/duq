## REMOVED Requirements

### Requirement: A stranger's start command gets the stranger's reply
**Reason**: its scenario was stated for a second account of Telegram on the production installation; the owner
decided on 22.12.2026 that what Duq does with a message of somebody who is not the owner is shown by unit tests, and
a scenario of a requirement cannot be retitled in place.
**Migration**: the requirement `A stranger's start command is answered as any text of a stranger` keeps the
behaviour, and has the scenario as `Pipeline: A stranger's start gets the stranger's reply`.

## ADDED Requirements

### Requirement: A stranger's start command is answered as any text of a stranger
The owner check SHALL come before the command: anybody but the owner who sends `/start` SHALL receive
`This is a private assistant. It does not talk to strangers.`, and nothing of the message SHALL be kept, as for any
other text of a stranger.

#### Scenario: Pipeline: A stranger's start gets the stranger's reply
- **GIVEN** a core whose owner is known in the channel in memory `example` as `4242`
- **WHEN** the channel hands over the command `/start` of the sender `41`
- **THEN** the channel is sent `This is a private assistant. It does not talk to strangers.` to `41` and nothing else,
  and the journal holds no new event
