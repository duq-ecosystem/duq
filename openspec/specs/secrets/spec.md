# secrets Specification

## Purpose

Duq keeps its own keys, those it presents to the outside itself, in one place: a table of its database in which
every value is sealed, so that a dump or a backup of the database reveals none of them.

## Requirements

### Requirement: Secrets are sealed in the database
Every key Duq presents to the outside itself SHALL be kept in the table `secrets`, its value sealed with an
authenticated cipher under the key `DUQ_STORE_KEY`, and bound to its name. A value SHALL open only with that key and
under the name it was kept under. A `DUQ_STORE_KEY` that is not 64 hexadecimal digits SHALL stop the program with
one line `duq: <error>` that names it and the exit code 1.

#### Scenario: The store holds no readable token
- **GIVEN** the production installation
- **WHEN** the table `secrets` is read with `psql`
- **THEN** it holds the rows `channel/telegram` and `engine/<DUQ_ENGINE>` for an engine with a key, and no column
  contains the bot's token or the provider's key

#### Scenario: Pipeline: A value is read back and is not stored readable
- **GIVEN** the store on the database of the integration tests
- **WHEN** `abc-secret` is put under `channel/telegram` and read back
- **THEN** the value read is `abc-secret`, and the column `sealed` of that row does not contain `abc-secret`

#### Scenario: Pipeline: A sealed value does not open under another name
- **GIVEN** a value sealed under the name `channel/telegram`
- **WHEN** it is opened under the name `engine/native`
- **THEN** it does not open

#### Scenario: Pipeline: Another key does not open the store
- **GIVEN** a value sealed with one key
- **WHEN** it is opened with another key
- **THEN** it does not open, and the error names `DUQ_STORE_KEY`

#### Scenario: Pipeline: Two sealings of one value differ
- **WHEN** one value is sealed twice under one name
- **THEN** the two sealed values differ and both open to the value

#### Scenario: Pipeline: Store key of a wrong form
- **GIVEN** `DUQ_STORE_KEY=abc`
- **WHEN** the core is started
- **THEN** it exits with 1 and standard error is one line that starts with `duq: ` and contains `DUQ_STORE_KEY`

### Requirement: The channel's credential is kept in the store
The credential of the default channel SHALL be kept in the store under `channel/<adapter name>` and nowhere else:
not in `.env`, not in a file, not in the environment of a container. A core started without it SHALL write
`duq: the channel <name> has no credential; run the install command on the server` and exit with code 1.

#### Scenario: A clean installation keeps the bot token in the store
- **GIVEN** the production server without an installation
- **WHEN** the owner runs the install command and enters the bot's token
- **THEN** the table `secrets` holds the row `channel/telegram`, `.env` holds `DUQ_STORE_KEY` and no
  `DUQ_TELEGRAM_BOT_TOKEN`, `docker compose exec duq env` shows no token, and the owner's first message is answered

#### Scenario: Pipeline: Core without a credential does not start
- **GIVEN** a store without a credential of the default channel
- **WHEN** the core is started
- **THEN** it exits with 1 and standard error is
  `duq: the channel telegram has no credential; run the install command on the server`

### Requirement: The credential is kept by a command
`duq credential` SHALL read the credential from standard input to its end, cut one trailing line break, and keep
it; an empty value SHALL be refused with `duq: the credential is empty` and the exit code 1. `duq credential --status`
SHALL exit with 0 when the credential is kept and the platform accepts it, with 1 and no output when none is kept or
the platform refuses it, and with 2 and one line `duq: <error>` when it cannot tell. Neither SHALL print a secret.

#### Scenario: Pipeline: Credential status and keeping
- **GIVEN** a store without a credential, and a channel whose check accepts `abc`
- **WHEN** `duq credential --status` runs, then `duq credential` with `abc` and a line break on standard input, then
  the status again
- **THEN** the statuses are 1 with no output, then 0, and the store holds `abc` under the default channel's name

#### Scenario: Pipeline: A kept credential the platform refuses is asked again
- **GIVEN** a store with a credential that the channel's check refuses
- **WHEN** `duq credential --status` runs
- **THEN** it exits with 1 and prints nothing

#### Scenario: Pipeline: Empty credential is refused
- **WHEN** `duq credential` runs with an empty standard input
- **THEN** it exits with 1 and standard error is `duq: the credential is empty`, and the store holds nothing

#### Scenario: Pipeline: Credential status of a store that fails
- **GIVEN** a store whose reads fail
- **WHEN** `duq credential --status` runs
- **THEN** it exits with 2 and standard error is one line that starts with `duq: `

### Requirement: The engine's key is one row of the store
A key or a token that the sign-in of an engine hands to Duq SHALL be kept in the store under
`engine/<adapter name>`. The table `credentials` SHALL NOT exist.

#### Scenario: A clean installation keeps the engine's key in the store
- **GIVEN** the production server without an installation
- **WHEN** the owner runs the install command with the engine `native` and enters the provider's key
- **THEN** the table `secrets` holds the row `engine/native`, the database has no table `credentials`, and the
  owner's first message is answered

#### Scenario: Pipeline: The engine's credentials are one row of the store
- **GIVEN** the engine's credentials of `native` on a store that also holds `channel/telegram`
- **WHEN** `K` is saved, loaded, removed and loaded again
- **THEN** the first load returns `K`, the second reports that nothing is kept, and `channel/telegram` is unchanged

### Requirement: The name of a secret is built in one place

The name `<kind>/<name>` of a secret SHALL be built only by the functions of `internal/secrets`. What the store keeps
of a node's key SHALL be computed only by `internal/nodes`.

#### Scenario: Pipeline: The names of the secrets are the stored ones

- **WHEN** the names of a channel `telegram`, an engine `native`, a node `home`, a connector `notion` and its sign-in
  are asked
- **THEN** they are `channel/telegram`, `engine/native`, `node/home`, `connector/notion` and `oauth/notion`

#### Scenario: A node connects after the names moved

- **WHEN** the new version is deployed
- **THEN** the server's node is connected, and `/engine` offers the engines
