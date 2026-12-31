# owner-identity Specification

## Purpose

Duq serves one owner. The first person who opens the pairing link of the installation becomes that owner; every
inbound message is checked against the owner before it starts a turn, and anybody else is told that Duq is not
theirs.

## Requirements

### Requirement: Duq knows people, not platform identifiers
Duq SHALL keep every person it knows as a user with an identifier of its own, and how that person is known in a
channel as an account: the channel, the platform's identifier of the person, and the address an answer to the person
goes to. A platform's identifier SHALL be the key of an account only, never of a user. At most one user SHALL be the
owner; the database SHALL refuse a second.

#### Scenario: Pipeline: The database refuses a second owner
- **GIVEN** a database with an owner
- **WHEN** a second user with `owner = true` is inserted
- **THEN** the insert fails, and the database holds one owner

#### Scenario: Pipeline: An unknown account resolves to nobody
- **GIVEN** a database with an owner known in `telegram` as `42`
- **WHEN** the account `telegram`, `41` is resolved
- **THEN** no user is found

### Requirement: Telegram pairs by the start link of the bot
In Telegram the link of a code SHALL be `https://t.me/<bot username>?start=<code>`, and a private message SHALL carry
the code when its text is `/start <code>`, which Telegram sends when Start is pressed on that link, or exactly
`<code>`.

#### Scenario: Pipeline: A Telegram message carries the code as a start command or as itself
- **GIVEN** the code `K7PQ2MXA`
- **WHEN** the texts `/start K7PQ2MXA`, `K7PQ2MXA`, `/start`, `k7pq2mxa` and `hello K7PQ2MXA` are checked
- **THEN** only the first two carry the code

#### Scenario: Pipeline: The Telegram link names the bot and the code
- **WHEN** the link of the bot `duq_bot` for the code `K7PQ2MXA` is made
- **THEN** it is `https://t.me/duq_bot?start=K7PQ2MXA`

### Requirement: Pairing again replaces the owner's account in that channel
Pairing when an owner exists SHALL keep the owner and SHALL leave the owner exactly one account in the paired
channel: the paired one. The first pairing SHALL create the owner.

#### Scenario: Pipeline: The first pairing creates the owner
- **GIVEN** a database without users
- **WHEN** the owner is paired with the account `telegram`, `42`, address `42`
- **THEN** the database holds one user, the owner, whose one account is `telegram`, `42`, address `42`

#### Scenario: Pipeline: Pairing again in a channel replaces the owner's account
- **GIVEN** an owner known in `telegram` as `42`
- **WHEN** the owner is paired with the account `telegram`, `43`, address `43`
- **THEN** the owner is the same user, `telegram`, `43` resolves to the owner, and `telegram`, `42` resolves to nobody

#### Scenario: Pipeline: Pairing the same account again keeps one account
- **GIVEN** an owner known in `telegram` as `42` with the address `42`
- **WHEN** the owner is paired with the account `telegram`, `42`, address `420`
- **THEN** the owner is the same user with one account in `telegram`, whose address is `420`

### Requirement: Pairing status tells whether an owner exists
`duq pair --status` SHALL exit with 0 when an owner exists, with 3 and no output when none exists, and with 2 and one
line `duq: <error>` on standard error when it cannot tell. It SHALL open the store as the core does at its start,
the migrations applied. A status that fails after `SIGINT` or `SIGTERM` arrived SHALL end as an interruption: the
exit status 130 and the line `duq: interrupted`.

#### Scenario: Pipeline: Pairing status without an owner
- **GIVEN** a database without an owner
- **WHEN** `duq pair --status` runs
- **THEN** it exits with 3 and prints nothing

#### Scenario: Pipeline: Pairing status on a database nothing has prepared
- **GIVEN** a database whose identity fails until the migrations are applied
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

### Requirement: An interrupt ends the pairing
`duq pair` SHALL end with the exit status 130 and the single line `duq: interrupted` on standard error, on a line of
its own, when it fails after `SIGINT` or `SIGTERM` arrived or when Ctrl-C is pressed in its styled wait.

#### Scenario: Ctrl-C ends the pairing
- **GIVEN** the install command waiting after `Open this link in Telegram: <link>`
- **WHEN** the owner presses Ctrl-C
- **THEN** the command prints `duq: interrupted` and ends with a non-zero status, and no owner is stored

#### Scenario: Pipeline: The line after Ctrl-C in the styled wait is a line of its own
- **GIVEN** the styled pairing on a terminal, waiting with `Waiting for you in Telegram`
- **WHEN** Ctrl-C is pressed and a line is written after the wait ended
- **THEN** the wait returns the interruption, and that line is a row of its own on the screen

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

### Requirement: The pairing on a terminal is styled
On a terminal `duq pair` SHALL show `Open this link in Telegram:`, under it the link as `link-buttons` draws it (one
OSC 8 hyperlink to the link in the accent colour alone on its line, the one dim hint line under it, no button), a QR
code of the link under the hint where the terminal has room for it, an animated duck with `Waiting for you in Telegram`
while it waits, and `✓ Owner: <name>` once paired. The link SHALL open only by the owner's click; Ctrl-C there SHALL
end it as an interrupt does.

#### Scenario: Pipeline: The pairing on a terminal shows the link, the duck and the owner
- **GIVEN** the styled screen on a terminal
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown and the wait ends with `Owner: Ann`
- **THEN** the screen shows `Open this link in Telegram:`, the link, the hint line and a duck with
  `Waiting for you in Telegram` while it waits, and `✓ Owner: Ann` in place of the duck's line once it ended

#### Scenario: Pipeline: The pairing link is one hyperlink with one hint line under it
- **GIVEN** the styled screen on a terminal
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown
- **THEN** the row under the prompt is exactly the link, the next row is
  `Ctrl+click opens the link · right-click copies it`, the screen holds no button, and the output holds one hyperlink,
  opened with `id=duq-link` and that exact link and closed, around exactly the link

#### Scenario: Pipeline: Without colours the pairing link keeps its hyperlink and its hint
- **GIVEN** the styled screen on a terminal with `NO_COLOR` set
- **WHEN** the link is shown
- **THEN** the output holds the link, the hint line and the one hyperlink, no colour sequence, no button and no QR code

#### Scenario: Pipeline: A dumb terminal gets the pairing link as text
- **GIVEN** the styled screen on a terminal with `TERM=dumb`
- **WHEN** the link is shown
- **THEN** the output is the prompt and the link, with no escape sequence, no hint line and no QR code

#### Scenario: The owner opens the bot by the QR code
- **GIVEN** the install command run over SSH from the owner's terminal of at least 80 columns and 24 rows, without an
  owner paired
- **WHEN** the owner points the phone's camera at the QR code under the hint and opens what it reads
- **THEN** Telegram on the phone opens the bot with the start code, and following it pairs the owner

#### Scenario: The owner opens the pairing link with Ctrl+click in the Claude desktop terminal
- **GIVEN** the install command run over SSH in the terminal panel of the Claude desktop application on Linux, without
  an owner paired
- **WHEN** the owner Ctrl+clicks the link under `Open this link in Telegram:`
- **THEN** the system browser opens the bot's page with the start code without a confirmation dialog, and following it
  pairs the owner

#### Scenario: The owner copies the pairing link in the Claude desktop terminal
- **GIVEN** the install command run over SSH in the terminal panel of the Claude desktop application on Linux, showing
  the pairing link
- **WHEN** the owner triple-clicks the link, presses Ctrl+Shift+C and pastes into the browser's address bar
- **THEN** the pasted text is exactly the link, and opening it shows the bot's page with the start code

### Requirement: The styled pairing shows a QR code of the link
On a terminal that shows colours, the styled pairing SHALL draw under the hint line a QR code of the pairing link, of
error correction level L with a quiet zone of 2 modules, in half-block characters (`▀`, `▄`, `█` and the space; two
rows of modules to a row of the terminal, one module to a column), dark modules in the ANSI 256 colour 16 on light
modules in 231. Where the terminal shows no colours, and in the plain pairing, there SHALL be no QR code.

#### Scenario: Pipeline: The QR code under the hint is the pairing link
- **GIVEN** the styled screen on a colour terminal of 100 columns and 30 rows
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown
- **THEN** the rows under the hint line, read as modules from their half-block characters, are the QR code of level L
  of the link with a quiet zone of 2 modules, and the empty line and the wait follow them

### Requirement: The QR code is drawn only where it fits
The styled pairing SHALL draw the QR code only when the terminal has at least as many columns as the code with its
quiet zone has modules, and at least as many rows as the code takes plus 5 (the prompt, the link, the hint line, the
empty line and the wait's line); otherwise it SHALL show the pairing without a QR code.

#### Scenario: Pipeline: A terminal exactly as large as the QR code needs shows it
- **GIVEN** the styled screen on a colour terminal exactly as wide as the code with its quiet zone and exactly as
  high as its rows plus 5
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown
- **THEN** the QR code is drawn

#### Scenario: Pipeline: A terminal too narrow or too short shows no QR code
- **GIVEN** the styled screen on a colour terminal one column narrower, and on one one row shorter, than the code
  needs
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown
- **THEN** the screen shows the prompt, the link and the hint line, and no half-block character

### Requirement: Without a terminal the pairing prints the link as text
When its standard input or its standard output is not a terminal, `duq pair` SHALL print
`Open this link in Telegram: <link>` as one line without any escape sequence, and no hint line.

#### Scenario: Pipeline: The plain pairing prints the link as one line
- **GIVEN** the plain pairing
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown
- **THEN** the output is `Open this link in Telegram: https://t.me/duq_bot?start=ABCDEFGH` and a line end, with no
  escape sequence

### Requirement: owner-identity is built of these packages
The capability SHALL be built of `internal/identity`, the port, which imports the standard library only;
`internal/identity/postgres`, its adapter, which imports the standard library, the port and
`github.com/jackc/pgx/v5`, and is imported only by `cmd/duq` and `test/integration`; `internal/pairing`, the
pairing of the owner, which imports the standard library, `internal/channel` and the port, and is imported only by
`cmd/duq`; and `internal/identity/identitytest`, imported by tests only.

#### Scenario: Pipeline: A channel adapter cannot import the identity
- **WHEN** the linter checks a file of a channel adapter that imports `internal/identity`
- **THEN** it fails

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

### Requirement: The configuration and the libraries of owner-identity
The packages of the capability SHALL read no variable: `cmd/duq` reads `DUQ_DEFAULT_CHANNEL`, the registered
channel adapter the owner is paired in, and `DUQ_POSTGRES_DSN`. Every statement SHALL go through
`github.com/jackc/pgx/v5` (`pgx.BeginFunc`, `pgx.CollectRows`); the identifier of a user is made by `uuidv7()` of
Postgres 18; a pairing code is five bytes of `crypto/rand` written by `encoding/base32` in an alphabet without look-alikes.

#### Scenario: Pipeline: A channel nobody registered cannot pair
- **GIVEN** `DUQ_DEFAULT_CHANNEL=nobody`
- **WHEN** `duq pair` is called through the program's function
- **THEN** it returns 1 and standard error is one line that starts with
  `duq: DUQ_DEFAULT_CHANNEL: unknown channel "nobody"`

### Requirement: A person Duq knows who is not the owner is a stranger
A sender whose account does not resolve to `User.Owner` SHALL never enter `"main"`, run core commands, or decide approval cards. When `Parts.Allowlist` is nil, a text gets the fixed stranger reply; when `Parts.Allowlist` is wired, their first private DM records `pending` and sends one zero-token `Allow / Block` card to the owner, drops `pending`/`blocked` messages and presses unstored, and runs `allowed` DMs in `"dm:<channel>:<sender>"`.

#### Scenario: Pipeline: A person Duq knows who is not the owner is a stranger
- **GIVEN** an agent without `Allowlist` whose identity resolves account `41` to a user who is not the owner, with a command of the core `probe`
- **WHEN** `41` sends `hello`, presses the approval card `1-1`, or presses the choice `probe:one`
- **THEN** the text is answered `This is a private assistant. It does not talk to strangers.` and the presses with nothing, the journal gains no event, and `probe` does not run

### Requirement: The identity in memory holds a person who is not the owner
`internal/identity/identitytest` SHALL hold a person who is not the owner, made by a method of the identity in
memory that tests alone call; the port SHALL gain no method for it. The contract of the port SHALL pass on the
identity in memory beside such a person.

#### Scenario: Pipeline: The identity in memory holds a person who is not the owner
- **GIVEN** an identity in memory that was made to know the account `7` of the channel `one`
- **WHEN** the contract of the identity port runs on it
- **THEN** every case passes, and the account `7` resolves to the same user, who has an identifier and is not the
  owner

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
channel and makes that person the owner through `PairOwner` of the `identity.Identity` it is given. It SHALL
declare no interface of its own, and SHALL import none of `net`, `net/http`, `os`, `os/exec`, `database/sql` and
`syscall`. `cmd/duq` SHALL hold the flags and the screen only.

#### Scenario: Pipeline: The person who sends the code becomes the owner
- **GIVEN** an identity in memory without an owner, and a channel in memory in which `Ann` sends the code
- **WHEN** `Owner` is called with that code
- **THEN** it returns `Ann`, and the identity holds one owner, whose one account is `Ann`'s in that channel

### Requirement: Duq persists the owner's current location and timezone
The core SHALL persist a user's current geographic coordinates (`latitude`, `longitude`, optional `accuracy_meters`), human-readable `place`, IANA `timezone`, `source`, and `updated_at` timestamp in Postgres behind `identity.Locations`, refusing out-of-range coordinates or invalid IANA timezones with `identity.ErrInvalidLocation`.

#### Scenario: Pipeline: Owner location persists across set, get, and clear
- **GIVEN** a paired owner in `identity.Locations`
- **WHEN** a valid location fix is stored, read back, updated, and cleared (and out-of-range coordinates or invalid timezones are attempted)
- **THEN** `GetLocation` reflects each stored state, `ClearLocation` removes it, and invalid fixes fail with `identity.ErrInvalidLocation`

### Requirement: Owner Telegram location pins update the database and live edits stay silent
When the owner sends a location or venue pin in Telegram, the core SHALL enrich missing `place` and `timezone` via `identity.Geocoder`, store the fix, and start a turn; periodic `edited_message` live-location updates from the owner SHALL update the stored fix silently without starting turns, while non-owner pins SHALL NOT overwrite the owner's location.

#### Scenario: Pipeline: Telegram location pins start an owner turn while live location edits update silently
- **GIVEN** a paired owner in Telegram and a configured `Locations` store and `Geocoder`
- **WHEN** the owner sends a Telegram location pin and then Telegram delivers `edited_message` live-location coordinate updates
- **THEN** the initial pin stores the enriched location and starts one turn, while the `edited_message` live-location updates overwrite the stored coordinates silently without appending new turns

### Requirement: The owner_location tool manages the owner's location on owner and trigger turns
The core SHALL offer the static tool `owner_location` (`get`, `set`, `clear`, `Consequences: false`) on owner and trigger turns only, geocoding place queries or coordinates via `identity.Geocoder`, and SHALL include `[owner location: ...]` on the active turn when set without mutating earlier prompt-cached turns.

#### Scenario: Pipeline: Owner location tool geocodes queries and coordinates and remains hidden from non-owners
- **GIVEN** an agent wired with `owner_location`, `Locations`, and `Geocoder`
- **WHEN** an owner or trigger turn calls `owner_location` (`get`, `set` by query or coordinates, `clear`) and a non-owner group participant turn lists tools
- **THEN** `owner_location` reads, geocodes, stores, and clears the owner's location on owner and trigger turns, injects `[owner location: ...]` on the active turn when set, and is absent from non-owner turns
