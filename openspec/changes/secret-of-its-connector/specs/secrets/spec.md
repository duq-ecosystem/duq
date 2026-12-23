## MODIFIED Requirements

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
A secret SHALL be named by a `secrets.Name`, whose text `<kind>/<name>` only `Channel`, `Engine`, `Node`,
`Connector` and `OAuth` of `internal/secrets` build. `Name.String` returns the text, which an adapter keeps as it
is; `Name.Of` returns the identity of the connector a name of `Connector` or `OAuth` is a secret of, and that
another name is of none. No other code SHALL build a name or read one, and the store SHALL take nothing else. The
zero `Name` has no meaning of its own.

#### Scenario: Pipeline: The credential of the default channel is kept under the name of its kind
- **WHEN** `duq credential` is called through the program's function with `abc` on its standard input
- **THEN** the store holds `abc` under `secrets.Channel` of the default channel

#### Scenario: Pipeline: The names of two kinds do not meet
- **GIVEN** a store in memory and the adapter of Postgres, each beside a store of connectors that keeps a connector,
  by the contract of the connectors' store
- **WHEN** a value is put under `secrets.Connector` of the connector's identity and another under `secrets.OAuth`
  of it
- **THEN** each name reads its own value, and deleting the first leaves the second

#### Scenario: The kept secrets are read under their names after the type
- **GIVEN** the production installation after the deployment of this change
- **WHEN** the core starts, the server's node opens its tunnel, and the owner asks for a tool of a connected server
  that has a key
- **THEN** the core is healthy, `GET /nodes/<DUQ_NODE_NAME>` returns 200, the tool answers, and the table `secrets`
  holds the rows it held, under the names it held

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
