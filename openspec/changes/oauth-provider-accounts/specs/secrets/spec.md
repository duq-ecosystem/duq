## MODIFIED Requirements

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

## ADDED Requirements

### Requirement: secrets.OAuthProvider names a shared OAuth provider store

`internal/secrets` SHALL provide `OAuthProvider(id string) Name` returning `"oauth-provider/" + id`, sealed under `DUQ_STORE_KEY` with `Name.Of()` returning `("", false)` so multi-account provider grants outlive individual connector rows until the last connector of that provider is removed.

#### Scenario: Pipeline: OAuthProvider returns oauth-provider/<id> unbound to a single connector
- **WHEN** `secrets.OAuthProvider("google")` is inspected via `String()` and `Of()`
- **THEN** `String()` returns `"oauth-provider/google"` and `Of()` returns `("", false)`
