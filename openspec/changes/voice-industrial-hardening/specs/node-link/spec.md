## MODIFIED Requirements

### Requirement: internal/node/host is the node's side of the machine
`internal/node/host` SHALL hold the node's host operations (`Installation`, `Readiness`, `InstallUnit`, `HudServer`, `LocalFiles`, `LocalActions`). `cmd/duq-node` and `pkg/node/local` SHALL be its only importers; `pkg/node` SHALL NOT import it. Of this module it SHALL import only `internal/atomicfile`, `internal/programs`, `internal/gen/duq/client/v1`, and `internal/gen/duq/client/v1/clientv1connect`, using `connectrpc.com/connect`, `google.golang.org/protobuf`, and `github.com/coder/websocket`.

#### Scenario: Pipeline: The node's application cannot import its side of the machine
- **WHEN** a file of `pkg/node`, or a file outside `cmd/duq-node` and `pkg/node/local`, imports `internal/node/host`
- **THEN** the linter refuses it

#### Scenario: The unit of the node is installed and started as before the move
- **GIVEN** the production server
- **WHEN** the install command of `README.md` is run again
- **THEN** `systemctl is-active duq-node` prints `active`, the unit file names the node's program and the `.env` of
  the install directory, and the journal of the unit holds a `ready` line written after the command
