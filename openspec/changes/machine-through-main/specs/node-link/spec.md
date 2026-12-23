## MODIFIED Requirements

### Requirement: The package internal/node/host is the node's side of the machine
`internal/node/host` SHALL hold what the node does outside its process: `Installation`, a directory, whose `Switch`
runs its `duq switch <engine>`; `Readiness`, whose `Ready` sends `READY=1` to `NOTIFY_SOCKET`, nothing when empty;
`InstallUnit`, the installer of the unit of the executable it is given. `cmd/duq-node`, its one importer, SHALL give
it the directory, links resolved, and the unit's path unresolved. Of this module it SHALL import `internal/atomicfile`
and `internal/programs`.

#### Scenario: Pipeline: The node's application cannot import its side of the machine
- **WHEN** a file of `internal/node`, or a file outside `cmd/duq-node`, imports `internal/node/host`
- **THEN** the linter refuses it

#### Scenario: The unit of the node is installed and started as before the move
- **GIVEN** the production server
- **WHEN** the install command of `README.md` is run again
- **THEN** `systemctl is-active duq-node` prints `active`, the unit file names the node's program and the `.env` of
  the install directory, and the journal of the unit holds a `ready` line written after the command

#### Scenario: A switch of the engine in the chat keeps the image of the installation
- **GIVEN** the production installation on the commit `H`
- **WHEN** the owner switches the engine with `/engine` and switches it back
- **THEN** each switch is answered, `GET /health` reports `H` after each, and `.env` holds the `DUQ_IMAGE` it held
