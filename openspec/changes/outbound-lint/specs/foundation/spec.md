## MODIFIED Requirements

### Requirement: What is outside the process is opened in one file
`cmd/duq/outside.go` SHALL be the one place that names what the core opens outside its process: the pool of
Postgres, the HTTP transport of the channel and the engine, the transport of the connectors, whose dialer refuses an
address that is not public through `code.dny.dev/ssrf`, the path of the program, the listener, and the dialer and the
gRPC client of the engine port. One function SHALL open the database and the store of secrets for the core and for
every command.

#### Scenario: Pipeline: A database that cannot be opened stops the core with its error
- **GIVEN** a complete environment and an outside whose database fails to open
- **WHEN** the core's function is called
- **THEN** it returns 1, standard error is one line that starts with `duq: `, and nothing listens

## ADDED Requirements

### Requirement: Only a program's outside.go opens a connection
Outside tests, no Go file but `cmd/duq/outside.go`, `cmd/duq-node/outside.go` and the host adapter's notification
of readiness to systemd's socket SHALL name what opens a connection or a listener: a dialer, a listener, a resolver,
`http.Transport`, a `net/http` call that makes its own client or server, an `httptest` server, a gRPC client, a pgx
pool or connection, an SMTP or RPC dial, a socket. Every other file SHALL take them as values.

#### Scenario: Pipeline: A connection opened outside outside.go fails the linter
- **WHEN** the linter checks a file under `internal/` or `cmd/`, other than an `outside.go` and a test, that builds a
  `net.Dialer`, a `net.ListenConfig` or an `http.Transport`, or calls `grpc.NewClient`, `http.Get` or `net.Listen`
- **THEN** it fails, naming the identifier and `a program opens a connection or a listener in its outside.go alone`

#### Scenario: Pipeline: A client that wraps a given transport passes the linter
- **WHEN** the linter checks a file under `internal/` that builds an `http.Client` whose `Transport` is a value it
  was given
- **THEN** it reports nothing for that literal

### Requirement: A client of a given transport refuses none
A constructor of this repository that wraps the `http.RoundTripper` it is given in an `http.Client` SHALL return an
error for a nil one: the client of the MCP servers, the client of the MCP Registry, and the bot of the Telegram
adapter.

#### Scenario: Pipeline: A client built without a transport is refused
- **WHEN** the client of the MCP servers, the client of the MCP Registry or the Telegram channel is built with a nil
  transport
- **THEN** its constructor returns an error
