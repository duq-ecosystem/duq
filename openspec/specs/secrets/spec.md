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
SHALL exit with 0 when a credential is kept and with 3 and no output when none is, asking no platform, and with 2 and
one line `duq: <error>` when it cannot tell. Neither SHALL print a secret.

#### Scenario: Pipeline: Credential status and keeping
- **GIVEN** a store without a credential
- **WHEN** `duq credential --status` runs, then `duq credential` with `abc` and a line break on standard input, then
  the status again
- **THEN** the statuses are 3 with no output, then 0, and the store holds `abc` under the default channel's name

#### Scenario: Pipeline: The status of a kept credential asks no platform
- **GIVEN** a store with a credential, and a channel whose check refuses it
- **WHEN** `duq credential --status` runs
- **THEN** it exits with 0 and prints nothing, and the channel's check was not called

#### Scenario: Pipeline: A kept credential the platform refuses is asked again
- **GIVEN** a store with a credential that the channel's check refuses
- **WHEN** `duq credential --accepted` runs
- **THEN** it exits with 3 and prints nothing

#### Scenario: Pipeline: Empty credential is refused
- **WHEN** `duq credential` runs with an empty standard input
- **THEN** it exits with 1 and standard error is `duq: the credential is empty`, and the store holds nothing

#### Scenario: Pipeline: Credential status of a store that fails
- **GIVEN** a store whose reads fail
- **WHEN** `duq credential --status` runs
- **THEN** it exits with 2 and standard error is one line that starts with `duq: `

### Requirement: The key of an engine without a runtime is kept in the store
The key that the sign-in of an engine without a runtime hands to Duq SHALL be kept in the store under
`engine/<adapter name>` and nowhere else: not in a file and not in `.env`. What the sign-in of an engine with a
runtime obtains SHALL NOT be kept in the store: it lies in the engine's directory, which the core does not mount.

#### Scenario: A clean installation keeps the engine's key in the store
- **GIVEN** the production server without an installation
- **WHEN** the owner runs the install command with the engine `native` and enters the provider's key
- **THEN** the table `secrets` holds the row `engine/native`, `.env` holds no key of the provider, and the owner's
  first message is answered

#### Scenario: Pipeline: The engine's credentials are one row of the store
- **GIVEN** the engine's credentials of an adapter on a store that also holds the credential of a channel
- **WHEN** `K` is saved, loaded, removed and loaded again
- **THEN** the first load returns `K`, the second reports that nothing is kept, and the channel's credential is
  unchanged

### Requirement: secrets is built of these packages
The capability SHALL be built of `internal/secrets`, the port, which imports the standard library only;
`internal/secrets/postgres`, the store in Postgres with its sealing, which imports the standard library, the port,
`github.com/jackc/pgx/v5` and `golang.org/x/crypto/chacha20poly1305`, and is imported only by `cmd/duq` and
`test/integration`; and `internal/secrets/secretstest`, the store in memory and the contract suite, imported by
tests only.

#### Scenario: Pipeline: The application cannot import the store of Postgres
- **WHEN** the linter checks a file of `internal/connectors/manager` that imports `internal/secrets/postgres`
- **THEN** it fails

### Requirement: The port secrets
`secrets.Store` SHALL have `Get(ctx, name Name) (string, error)`, which returns `secrets.ErrNotFound` for a name not
held; `Put(ctx, name Name, value string) error`, which replaces an older value, and keeps nothing and returns
`secrets.ErrNoConnector` for a secret of a connector that is not kept; and `Delete(ctx, name Name) error`, no error
for a name not held. A secret of a connector SHALL be held only while its connector is kept. The port SHALL know
nothing of the sealing.

#### Scenario: Pipeline: A deleted secret is not found
- **GIVEN** a store that holds a value under a name
- **WHEN** the name is deleted and read
- **THEN** the read returns `secrets.ErrNotFound`, and another name of the store reads as before

#### Scenario: Pipeline: The secret of a connector that is not kept is refused
- **GIVEN** a store in memory and the adapter of Postgres, each by the contract of the port, with no connector kept
- **WHEN** a value is put under `secrets.Connector("a")`, and another under `secrets.OAuth("a")`
- **THEN** each put returns `secrets.ErrNoConnector`, and each name reads `secrets.ErrNotFound`

### Requirement: The name of a secret is made in one place
A secret SHALL be named by `secrets.Name` (`<kind>/<name>`), built only by `Channel`, `Engine`, `Node`, `Nest`, `NodesTLS`, `Hub`, `Connector`, `OAuth` and `OAuthProvider` in `internal/secrets`. `Name.String` returns the text; `Name.Of` returns the connector identity for `Connector` and `OAuth`, or `("", false)` otherwise. No other code SHALL build or parse a name, `Store` SHALL take nothing else, and the zero `Name` has no meaning.

#### Scenario: Pipeline: The credential of the default channel is kept under the name of its kind
- **WHEN** `duq credential` is called through the program's function with `abc` on its standard input
- **THEN** the store holds `abc` under `secrets.Channel` of the default channel

#### Scenario: Pipeline: The names of two kinds do not meet
- **GIVEN** a store in memory and the adapter of Postgres, each beside a store of connectors that keeps a connector, by the contract of the connectors' store
- **WHEN** a value is put under `secrets.Connector` of the connector's identity and another under `secrets.OAuth` of it
- **THEN** each name reads its own value, and deleting the first leaves the second

#### Scenario: The kept secrets are read under their names after the type
- **GIVEN** the production installation after the deployment of this change
- **WHEN** the core starts, the server's node opens its tunnel, and the owner asks for a tool of a connected server that has a key
- **THEN** the core is healthy, `GET /nodes/<DUQ_NODE_NAME>` returns 200, the tool answers, and the table `secrets` holds the rows it held, under the names it held

### Requirement: The sealed value is a nonce followed by the sealing
`postgres.NewSealer`, given the name of the key's variable and the key, SHALL refuse a key that is not 64
hexadecimal digits with `<variable>: the key is not 64 hexadecimal digits`. `Seal` SHALL return a fresh random nonce
of 24 bytes followed by the value sealed by XChaCha20-Poly1305 with the secret's name as additional data; `Open` of a
value that does not open SHALL fail with
`the secret <name> does not open with DUQ_STORE_KEY: <cause>`.

#### Scenario: Pipeline: A sealed value shorter than its nonce does not open
- **WHEN** ten bytes are opened under a name
- **THEN** the opening fails, and its error names the secret and `DUQ_STORE_KEY`

### Requirement: What secrets stores
The store SHALL be the table `secrets`, one row per secret: its name, its sealed value and, for a secret of a
connector, a reference to `connectors.id` that deletes the row with the connector and refuses one without it. It
keeps `channel/<adapter>`, a channel's credential; `engine/<adapter>`, an engine's key; `node/<name>`, the SHA-256
of a node's key; and, by the identity of a connector, `connector/<identity>`, its secret headers, and
`oauth/<identity>`, its sign-in, each one JSON object.

#### Scenario: Pipeline: The migrations create the table secrets
- **WHEN** the migrations are applied to an empty database
- **THEN** the database holds the table this statement of `internal/migrations/0001_schema.sql` declares, with the
  column `0008_secrets_of_connectors.sql` adds:

```sql
CREATE TABLE secrets (
    name   text  PRIMARY KEY,
    sealed bytea NOT NULL
);

ALTER TABLE secrets ADD COLUMN connector text REFERENCES connectors (id) ON DELETE CASCADE;
```

#### Scenario: Pipeline: The migration keeps the secrets of the kept connectors and no other
- **GIVEN** a database as the migrations before `0008_secrets_of_connectors.sql` leave it, with a connector, its
  secrets `connector/<identity>` and `oauth/<identity>`, a secret `oauth/<identity>` of an identity no connector
  has, and the secret `channel/chat`
- **WHEN** the migrations are applied
- **THEN** the store reads the two secrets of the connector and `channel/chat` as they were, the secret of no
  connector is gone, and the removal of the connector leaves neither of its secrets

### Requirement: The configuration and the libraries of secrets
The capability SHALL read one variable, through `cmd/duq`: `DUQ_STORE_KEY`, 64 hexadecimal digits, generated by the
installer and without a default; a lost key leaves the store unreadable. The sealing SHALL be
`golang.org/x/crypto/chacha20poly1305` (`NewX`) with nonces of `crypto/rand`, and every statement SHALL go through
`github.com/jackc/pgx/v5`. No cipher and no encoding of the sealed value is written by hand.

#### Scenario: Pipeline: A command that opens the store refuses a key of a wrong form
- **GIVEN** `DUQ_STORE_KEY=abc`
- **WHEN** `duq credential --status` is called through the program's function
- **THEN** it returns 2, and standard error is one line that names `DUQ_STORE_KEY` and does not contain `abc`

### Requirement: The name of a secret is built by internal/secrets alone

The name `<kind>/<name>` of a secret SHALL be built only by the functions of `internal/secrets`. What the store keeps
of a node's key SHALL be computed only by `internal/nodes`.

#### Scenario: A node connects after the names moved

- **WHEN** the new version is deployed
- **THEN** the server's node is connected, and `/engine` offers the engines

### Requirement: The platform is asked about the kept credential by a flag of its own
`duq credential --accepted` SHALL exit with 0 when a credential is kept and the channel's check with its platform
accepts it, with 3 and no output when none is kept or the platform refuses it, and with 2 and one line `duq: <error>`
when it cannot tell, a platform that does not answer included. No other command of the core but the core itself at
its start SHALL ask the platform about a kept credential.

#### Scenario: Pipeline: The platform accepts only a kept credential
- **GIVEN** a channel whose check accepts `abc`, and a store with no credential, and then with `abc`
- **WHEN** `duq credential --accepted` runs for each
- **THEN** it exits with 3 and with 0, and prints nothing

### Requirement: The credentials table is absent and the engine's key is in secrets
A key or a token that the sign-in of an engine hands to Duq SHALL be kept in the store under
`engine/<adapter name>`. The table `credentials` SHALL NOT exist.

#### Scenario: A clean installation keeps the engine's key in the store and has no credentials table
- **GIVEN** the production server without an installation
- **WHEN** the owner runs the install command with the engine `native` and enters the provider's key
- **THEN** the table `secrets` holds the row `engine/native`, the database has no table `credentials`, and the
  owner's first message is answered

#### Scenario: Pipeline: The engine's key in the store leaves the channel's credential unchanged
- **GIVEN** the engine's credentials of `native` on a store that also holds `channel/telegram`
- **WHEN** `K` is saved, loaded, removed and loaded again
- **THEN** the first load returns `K`, the second reports that nothing is kept, and `channel/telegram` is unchanged

### Requirement: secrets.NodesTLS names the nodes TLS keypair

`internal/secrets` SHALL provide `NodesTLS() Name` returning `"tls/nodes"`, sealed under `DUQ_STORE_KEY` like every other secret in `secrets`.

#### Scenario: Pipeline: NodesTLS returns tls/nodes
- **WHEN** `secrets.NodesTLS().String()` is called
- **THEN** it returns `"tls/nodes"`

### Requirement: secrets.OAuthProvider names a shared OAuth provider store

`internal/secrets` SHALL provide `OAuthProvider(id string) Name` returning `"oauth-provider/" + id`, sealed under `DUQ_STORE_KEY` with `Name.Of()` returning `("", false)` so multi-account provider grants outlive individual connector rows until the last connector of that provider is removed.

#### Scenario: Pipeline: OAuthProvider returns oauth-provider/<id> unbound to a single connector
- **WHEN** `secrets.OAuthProvider("google")` is inspected via `String()` and `Of()`
- **THEN** `String()` returns `"oauth-provider/google"` and `Of()` returns `("", false)`
