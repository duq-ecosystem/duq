## MODIFIED Requirements

### Requirement: The name of a secret is made in one place
A secret SHALL be named by a `secrets.Name`, whose text `<kind>/<name>` only `Channel`, `Engine`, `Node`,
`Connector`, `OAuth` and `Hub` of `internal/secrets` build. `Name.String` returns the text, which an adapter keeps
as it is; `Name.Of` returns the identity of the connector a name of `Connector` or `OAuth` is a secret of, and that
another name is of none. No other code SHALL build a name or read one, and the store SHALL take nothing else. The
zero `Name` means nothing.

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

#### Scenario: Pipeline: The key of the hub link is named by its kind
- **WHEN** the name of the hub's `link` is asked
- **THEN** it is `hub/link`

### Requirement: What secrets stores
The store SHALL be the table `secrets`, a row per secret: its name, its sealed value and, for one of a connector, a
reference to `connectors.id` that deletes the row with the connector and refuses one without it. It keeps
`channel/<adapter>`, `engine/<adapter>`, `node/<name>` (the SHA-256 of a node's key), `hub/link` (the key of the hub
link) and, by a connector's identity, `connector/<identity>`, its headers, and `oauth/<identity>`, its sign-in, each a
JSON object.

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
