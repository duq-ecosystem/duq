## MODIFIED Requirements

### Requirement: What secrets stores
The store SHALL be the table `secrets`, one row per secret: its name and its sealed value, replaced by a put and
removed by a delete. It keeps `channel/<adapter>`, a channel's credential; `engine/<adapter>`, the key of an engine
without a runtime; `node/<name>`, the SHA-256 of a node's key in hexadecimal; `connector/<identity>`, a server's
secret headers as one JSON object; and `oauth/<identity>`, a server's sign-in as one JSON object, by the identity
the store of connectors gave the connector.

#### Scenario: Pipeline: The migrations create the table secrets
- **WHEN** the migrations are applied to an empty database
- **THEN** the database holds the table this statement of `internal/migrations/0001_schema.sql` declares:

```sql
CREATE TABLE secrets (
    name   text  PRIMARY KEY,
    sealed bytea NOT NULL
);
```
