## MODIFIED Requirements

### Requirement: The port secrets
`secrets.Store` SHALL have `Get(ctx context.Context, name Name) (string, error)`, the value of a name, which returns
`secrets.ErrNotFound` for a name the store does not hold; `Put(ctx context.Context, name Name, value string) error`,
which replaces an older value; and `Delete(ctx context.Context, name Name) error`, which is no error for a name not
held. The port SHALL know nothing of the sealing.

#### Scenario: Pipeline: A deleted secret is not found
- **GIVEN** a store that holds a value under a name
- **WHEN** the name is deleted and read
- **THEN** the read returns `secrets.ErrNotFound`, and another name of the store reads as before

### Requirement: The name of a secret is made in one place
A secret SHALL be named by a `secrets.Name`, a value whose text `<kind>/<name>` only the functions of
`internal/secrets` build: `Channel`, `Engine`, `Node`, `Connector` and `OAuth`, for the kinds `channel`, `engine`,
`node`, `connector` and `oauth`. `Name.String` returns the text, which an adapter of the store keeps as it is. No
other code SHALL build a name: a text is no `Name`, and the store takes nothing else. The zero `Name` has the empty
text, which no function builds; the store gives it no meaning of its own.

#### Scenario: Pipeline: The credential of the default channel is kept under the name of its kind
- **WHEN** `duq credential` is called through the program's function with `abc` on its standard input
- **THEN** the store holds `abc` under `secrets.Channel` of the default channel

#### Scenario: Pipeline: The names of two kinds do not meet
- **GIVEN** a store in memory and the adapter of Postgres, each by the contract of the port
- **WHEN** a value is put under `secrets.Connector("a")` and another under `secrets.OAuth("a")`
- **THEN** each name reads its own value, and deleting the first leaves the second

#### Scenario: The kept secrets are read under their names after the type
- **GIVEN** the production installation after the deployment of this change
- **WHEN** the core starts, the server's node opens its tunnel, and the owner asks for a tool of a connected server
  that has a key
- **THEN** the core is healthy, `GET /nodes/<DUQ_NODE_NAME>` returns 200, the tool answers, and the table `secrets`
  holds the rows it held, under the names it held
