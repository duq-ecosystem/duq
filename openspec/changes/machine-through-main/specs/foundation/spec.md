## MODIFIED Requirements

### Requirement: What is outside the process is opened in one file
`cmd/duq/outside.go` SHALL be the one place that names what the core opens outside its process: the pool of
Postgres, the HTTP transport of the channel and the engine, the transport of the connectors, the path of the program,
the listener, the dialer and the gRPC client of the engine port, and the stack and the machine through which
`duq install`, `duq switch` and `duq deploy` start a program. One function SHALL open the database and the store of
secrets for the core and for every command.

#### Scenario: Pipeline: A database that cannot be opened stops the core with its error
- **GIVEN** a complete environment and an outside whose database fails to open
- **WHEN** the core's function is called
- **THEN** it returns 1, standard error is one line that starts with `duq: `, and nothing listens

#### Scenario: Pipeline: The installer runs through the stack its outside gives
- **GIVEN** an outside whose program lies in a directory of the test and whose stack has no Compose project and
  starts nothing
- **WHEN** `duq install` is called through the program's function
- **THEN** the installation reaches the replacement of `compose.yaml` in that directory, and no program was started

## ADDED Requirements

### Requirement: The transport of the connectors is the standard library's
The transport of the connectors SHALL be a clone of the standard library's `http.DefaultTransport`, with its bounds
of an idle connection and of a TLS handshake, whose dialer refuses an address that is not public through
`code.dny.dev/ssrf`, and which uses no proxy.

#### Scenario: Pipeline: The transport of the connectors closes an idle connection and bounds a handshake
- **WHEN** the transport of the connectors of the real outside is read
- **THEN** its bound of an idle connection and its bound of a TLS handshake are above zero, and it has no proxy

### Requirement: What the node takes of the machine is given by main
`main` of `cmd/duq-node` SHALL give the function it calls the dial of the core and the path of the running program,
as the struct `outside` of `cmd/duq-node/outside.go`; no other file of `cmd/duq-node` SHALL dial the core or ask the
machine for that path. The path SHALL be read once, when the program starts: a program without a path SHALL end
with that error, whatever its command.

#### Scenario: Pipeline: A core the node cannot dial is told by the variable of its address
- **GIVEN** a complete environment and an outside whose dial fails with `no way to <address>`
- **WHEN** the node's function is called
- **THEN** it returns 1 and standard error is `duq-node: DUQ_NODE_CORE_ADDR: no way to <DUQ_NODE_CORE_ADDR>`

#### Scenario: Pipeline: A node whose program has no path does not start
- **GIVEN** a complete environment and an outside whose path of the program fails with `no program`, or is a path
  of nothing
- **WHEN** the node's function is called, with no command and with `install`
- **THEN** it returns 1, standard error is one line of `duq-node: ` with that failure, and the core was not dialled
