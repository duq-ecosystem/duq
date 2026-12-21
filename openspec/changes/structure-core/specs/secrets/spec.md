## REMOVED Requirements

### Requirement: The engine's key is kept in the store

**Reason**: It says that every engine's key or token is kept in the store. The token of an engine with a runtime is
kept in the file `credential` of the engine's directory, apart from Duq's keys. Its scenario
`The schema has no table of credentials` demands a test of a table's absence, which shows nothing.

**Migration**: `The key of an engine without a runtime is kept in the store` below, with the two other scenarios.

## ADDED Requirements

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
`secrets.Store` SHALL have `Get(ctx context.Context, name string) (string, error)`, which returns
`secrets.ErrNotFound` for a name the store does not hold; `Put(ctx context.Context, name, value string) error`,
which replaces an older value; and `Delete(ctx context.Context, name string) error`, which is no error for a name
not held. The port SHALL know nothing of the sealing.

#### Scenario: Pipeline: A deleted secret is not found
- **GIVEN** a store that holds a value under a name
- **WHEN** the name is deleted and read
- **THEN** the read returns `secrets.ErrNotFound`, and another name of the store reads as before

### Requirement: The name of a secret is made in one place
A secret SHALL be named `<kind>/<name>` by a function of `internal/secrets` and by no other code:
`Channel(adapter string) string`, `Engine(adapter string) string`, `Node(name string) string`,
`Connector(name string) string` and `OAuth(name string) string`, for the kinds `channel`, `engine`, `node`,
`connector` and `oauth`.

#### Scenario: Pipeline: The credential of the default channel is kept under the name of its kind
- **WHEN** `duq credential` is called through the program's function with `abc` on its standard input
- **THEN** the store holds `abc` under `secrets.Channel` of the default channel

### Requirement: The sealed value is a nonce followed by the sealing
`postgres.NewSealer(variable, key string) (*Sealer, error)` SHALL refuse a key that is not 64 hexadecimal digits
with `<variable>: the key is not 64 hexadecimal digits`. `Seal(name, value string) []byte` SHALL return a fresh random
nonce of 24 bytes followed by the value sealed by XChaCha20-Poly1305 with the name as additional data;
`Open(name string, sealed []byte) (string, error)` SHALL fail with
`the secret <name> does not open with DUQ_STORE_KEY: <cause>`.

#### Scenario: Pipeline: A sealed value shorter than its nonce does not open
- **WHEN** ten bytes are opened under a name
- **THEN** the opening fails, and its error names the secret and `DUQ_STORE_KEY`

### Requirement: What secrets stores
The store SHALL be the table `secrets`, one row per secret: its name and its sealed value, replaced by a put and
removed by a delete. It keeps `channel/<adapter>`, a channel's credential; `engine/<adapter>`, the key of an engine
without a runtime; `node/<name>`, the SHA-256 of a node's key in hexadecimal; `connector/<name>`, a server's secret
headers as one JSON object; and `oauth/<name>`, a server's sign-in as one JSON object.

#### Scenario: Pipeline: The migrations create the table secrets
- **WHEN** the migrations are applied to an empty database
- **THEN** the database holds the table this statement of `internal/migrations/0001_schema.sql` declares:

```sql
CREATE TABLE secrets (
    name   text  PRIMARY KEY,
    sealed bytea NOT NULL
);
```

### Requirement: The configuration and the libraries of secrets
The capability SHALL read one variable, through `cmd/duq`: `DUQ_STORE_KEY`, 64 hexadecimal digits, generated by the
installer and without a default; a lost key leaves the store unreadable. The sealing SHALL be
`golang.org/x/crypto/chacha20poly1305` (`NewX`) with nonces of `crypto/rand`, and every statement SHALL go through
`github.com/jackc/pgx/v5`. No cipher and no encoding of the sealed value is written by hand.

#### Scenario: Pipeline: A command that opens the store refuses a key of a wrong form
- **GIVEN** `DUQ_STORE_KEY=abc`
- **WHEN** `duq credential --status` is called through the program's function
- **THEN** it returns 2, and standard error is one line that names `DUQ_STORE_KEY` and does not contain `abc`

### Requirement: The budget of secrets
Working code, blank lines and comment lines left out, SHALL be at most: `internal/secrets` 26 lines,
`internal/secrets/postgres` 80. Tests SHALL be at most: `internal/secrets` 16, `internal/secrets/postgres` 80. The
store in memory and the contract suite `internal/secrets/secretstest` are counted in `test-pyramid`.

#### Scenario: The packages of secrets are within their budget
- **GIVEN** the commit the production installation runs
- **WHEN** the lines of each of these packages are counted, blank lines and comment lines left out
- **THEN** none is above its number
