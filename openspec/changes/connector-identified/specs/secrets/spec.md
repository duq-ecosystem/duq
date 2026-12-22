## MODIFIED Requirements

### Requirement: Secrets are sealed in the database

Every key Duq presents to the outside itself SHALL be kept sealed in the database: in the table `secrets`, or, a
connector's, in the row of that connector. Each value SHALL be sealed with an authenticated cipher under the key
`DUQ_STORE_KEY` and bound to its name, and SHALL open only with that key and under that name. A `DUQ_STORE_KEY` that
is not 64 hexadecimal digits SHALL stop the program with one line `duq: <error>` that names it and the exit code 1.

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

### Requirement: What secrets stores

The store SHALL be the table `secrets`, one row per secret: its name and its sealed value, replaced by a put and
removed by a delete. It keeps `channel/<adapter>`, a channel's credential; `engine/<adapter>`, the key of an engine
without a runtime; and `node/<name>`, the SHA-256 of a node's key in hexadecimal. It SHALL keep no row of a connector:
a server's secret headers and its sign-in are sealed in the connector's row, under `connector/<name>` and
`oauth/<name>`.

#### Scenario: Pipeline: The migrations create the table secrets
- **WHEN** the migrations are applied to an empty database
- **THEN** the database holds the table this statement of `internal/migrations/0001_schema.sql` declares:

```sql
CREATE TABLE secrets (
    name   text  PRIMARY KEY,
    sealed bytea NOT NULL
);
```
