## MODIFIED Requirements

### Requirement: The port identity
`identity.Identity` SHALL offer `Resolve`, `Owner`, `PairOwner`, and `SetLanguage` (updating a user's stored language when given a non-empty trimmed tag). `User` SHALL hold `ID`, `Owner`, and `Language`; `Account` SHALL hold `Channel`, `ExternalID`, and `Address`. `channel.Peer` and `channel.Inbound` SHALL carry `Language`, populated in `internal/channel/telegram` from `From.LanguageCode` and persisted by `pairing.Owner` via `SetLanguage`.

#### Scenario: Pipeline: The owner is returned with the accounts of every channel
- **GIVEN** an identity whose owner was paired in two channels
- **WHEN** the owner is asked
- **THEN** it is returned with both accounts, ordered by the channel's name

#### Scenario: Pipeline: Pairing and SetLanguage persist and update the owner's language
- **GIVEN** an identity paired through `pairing.Owner` with a peer carrying `Language: "ru"`
- **WHEN** `Owner` and `Resolve` are called, then `SetLanguage` is called with `""` and then with `"en"`
- **THEN** `Owner` and `Resolve` first report `Language: "ru"`, the empty `SetLanguage` keeps `"ru"`, and `"en"`
  updates both `Owner` and `Resolve` to `Language: "en"`

### Requirement: The owner is made in one transaction
`PairOwner` of `internal/identity/postgres` SHALL, in one transaction, lock the owner's row or insert the owner when there is none, delete the owner's other accounts of the account's channel, and insert the account or give an existing row of that channel and identifier the address and the owner. A second owner SHALL be refused by the index `users_one_owner`, not by the code.

#### Scenario: Pipeline: Pairing in another channel makes no second owner
- **GIVEN** an owner paired in one channel
- **WHEN** the owner is paired in another channel
- **THEN** the identity holds one user, the owner, with an account in each channel

### Requirement: What owner-identity stores
The capability SHALL store people in `users` (`id`, `owner`, `created_at`, and `language text NOT NULL DEFAULT ''` added by `0019_owner_language.sql`, with partial unique index `users_one_owner`) and channel accounts in `channel_accounts`, keyed by channel and platform identifier. Who the owner is SHALL be kept nowhere else, and the capability keeps no secret.

#### Scenario: Pipeline: The migrations create the tables of the people
- **WHEN** the migrations are applied to an empty database
- **THEN** the database holds what `internal/migrations/0001_schema.sql` and `0019_owner_language.sql` declare for
  `users` (`id`, `owner`, `created_at`, `language`) and `channel_accounts` (`channel`, `external_id`, `address`,
  `user_id`, `created_at`)

#### Scenario: Pipeline: Migration 19 adds language to users without losing existing owners
- **GIVEN** a database migrated through version 18 holding an owner row in `users`
- **WHEN** `migrations.Up` applies `0019_owner_language.sql`
- **THEN** the existing owner row remains with `language = ''` and subsequent `SetLanguage` persists the updated tag
