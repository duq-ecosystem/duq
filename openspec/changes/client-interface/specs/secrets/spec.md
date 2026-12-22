## MODIFIED Requirements

### Requirement: The name of a secret is made in one place
A secret SHALL be named `<kind>/<name>` by a function of `internal/secrets` and by no other code:
`Channel`, `Engine`, `Node`, `Connector`, `OAuth` and `Hub`, for the kinds `channel`, `engine`, `node`,
`connector`, `oauth` and `hub`.

#### Scenario: Pipeline: The credential of the default channel is kept under the name of its kind
- **WHEN** `duq credential` is called through the program's function with `abc` on its standard input
- **THEN** the store holds `abc` under `secrets.Channel` of the default channel

#### Scenario: Pipeline: The key of the hub link is named by its kind
- **WHEN** the name of the hub's `link` is asked
- **THEN** it is `hub/link`

### Requirement: What secrets stores
The store SHALL be the table `secrets`, one row per secret: its name and its sealed value, replaced by a put and
removed by a delete. It keeps `channel/<adapter>`, a channel's credential; `engine/<adapter>`, the key of an engine
without a runtime; `node/<name>`, the SHA-256 of a node's key in hexadecimal; `connector/<name>`, a server's secret
headers as one JSON object; `oauth/<name>`, a server's sign-in as one JSON object; and `hub/link`, the key of the
hub link.

#### Scenario: Pipeline: The migrations create the table secrets
- **WHEN** the migrations are applied to an empty database
- **THEN** the database holds the table this statement of `internal/migrations/0001_schema.sql` declares:

```sql
CREATE TABLE secrets (
    name   text  PRIMARY KEY,
    sealed bytea NOT NULL
);
```
