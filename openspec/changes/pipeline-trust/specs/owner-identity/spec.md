## MODIFIED Requirements

### Requirement: Pairing status tells whether an owner exists
`duq pair --status` SHALL exit with 0 when an owner exists, with 3 and no output when none exists, and with 2 and one
line `duq: <error>` on standard error when it cannot tell. A status that fails after `SIGINT` or `SIGTERM` arrived
SHALL end as an interruption: the exit status 130 and the line `duq: interrupted`.

#### Scenario: Pipeline: Pairing status without an owner
- **GIVEN** a database without an owner
- **WHEN** `duq pair --status` runs
- **THEN** it exits with 3 and prints nothing

#### Scenario: Pipeline: Pairing status reports an error
- **GIVEN** `DUQ_POSTGRES_DSN` pointing to a closed port
- **WHEN** `duq pair --status` runs
- **THEN** it exits with 2 and standard error is one line that starts with `duq: ` and contains `DUQ_POSTGRES_DSN`

#### Scenario: Pipeline: An interrupted pairing status ends as an interruption
- **GIVEN** the built program `duq` and a database address whose listener accepts the connection and answers nothing
- **WHEN** `duq pair --status` runs and receives `SIGINT` once it has connected
- **THEN** it exits with 130 and standard error is `duq: interrupted`

## REMOVED Requirements

### Requirement: The owner is paired by a known identifier
**Reason**: the one caller of `duq pair --external-id` was the installer's pairing of an old configuration by
`DUQ_TELEGRAM_OWNER_ID`, which the owner cut on 21.12.2026 and which the installer does not have. What remained
was a way to make any identifier the owner without the platform, kept for a test.
**Migration**: the owner is paired by `duq pair`, by the link of the channel. The flag is refused as any flag the
command does not have.

### Requirement: The pairing of the owner is three functions
**Reason**: its third function, `OwnerByIdentifier`, had the removed flag as its one caller.
**Migration**: the requirement `The pairing of the owner is two functions` keeps `Code` and `Owner`.

### Requirement: The owner is paired by a code
**Reason**: its scenario `Message without the code does not pair` was stated for a second account of Telegram on the
production installation; the owner decided on 22.12.2026 that what Duq does with a message of somebody who is not
the owner is shown by unit tests, and a scenario of a requirement cannot be retitled in place.
**Migration**: the requirement `The sender of the pairing code becomes the owner` keeps the behaviour and the other
scenarios, and has that scenario as `Pipeline: Message without the code does not pair`.

## ADDED Requirements

### Requirement: The sender of the pairing code becomes the owner
`duq pair` SHALL make a code of 8 cryptographically random characters of `ABCDEFGHJKLMNPQRSTUVWXYZ23456789`, kept
only in its process; SHALL print `Open this link in Telegram: <link>` with the channel's link for the code; SHALL make
the sender of the first private message that carries the code the owner; and SHALL print `Owner: <name>`. Other
messages of the wait SHALL be confirmed and ignored.

#### Scenario: Owner is paired by the link
- **GIVEN** a database without an owner, and a bot `duq_bot`
- **WHEN** `duq pair` runs and the user `Ann` opens the link it printed in Telegram
- **THEN** it has printed `Open this link in Telegram: https://t.me/duq_bot?start=<code>`, where `<code>` is 8
  characters of the alphabet, then `Owner: Ann`, and exits with 0
- **AND** `duq pair --status` exits with 0, and `duq pair --external-id 42` ends with
  `duq: flag provided but not defined: -external-id`

#### Scenario: Pipeline: Message without the code does not pair
- **GIVEN** a Telegram channel whose updates are the private message `hello` of the user `7` and then the private
  message of the user `4242` whose text is the code
- **WHEN** the channel is asked for the person who sent the code
- **THEN** it returns the user `4242`, and it has confirmed both updates to Telegram, so that the core, once started,
  receives neither message

#### Scenario: Pipeline: Pairing codes are random characters of the alphabet
- **WHEN** two pairing codes are made
- **THEN** each has 8 characters of `ABCDEFGHJKLMNPQRSTUVWXYZ23456789`, and they differ

### Requirement: The pairing of the owner is two functions
`internal/pairing` SHALL offer `Code`, a new code, and `Owner`, which waits for the person who sends the code in a
channel and makes that person the owner through the identity's `PairOwner` (`Owners`). `cmd/duq` SHALL hold the
flags and the screen only.

#### Scenario: Pipeline: The person who sends the code becomes the owner
- **GIVEN** an identity in memory without an owner, and a channel in memory in which `Ann` sends the code
- **WHEN** `Owner` is called with that code
- **THEN** it returns `Ann`, and the identity holds one owner, whose one account is `Ann`'s in that channel
