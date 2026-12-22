## REMOVED Requirements

### Requirement: The ports Machine and Core of the installer
**Reason**: `install.Core` is a port of one method with one implementation, `compose.Core`, and no double: the
deployment, its one caller, has no test by rule.
**Migration**: `The port Machine of the installer` keeps `Run`, `Pull` and `CopyProgram` with their two scenarios,
and holds `Version`.

## ADDED Requirements

### Requirement: The port Machine of the installer

`internal/install` SHALL declare `Machine` (`Run`, `Pull`, `CopyProgram`, `Version`) and no port `Core`. `Run` SHALL
start a program in the install directory with the machine's variables and the given ones; a failure names the
command line. `CopyProgram` SHALL put the named program of an image at a path, renamed over it, and leave no
container. `Version` SHALL return the `version` a 200 to `GET` of a path at a port on `127.0.0.1` holds, else an
error naming the path.

#### Scenario: Pipeline: The installer of a runtime runs with the home directory it is given
- **GIVEN** an engine adapter with a runtime that is not installed, and a machine in memory
- **WHEN** the installer runs with the home directory `/home/ann`
- **THEN** the machine was asked to run `sh -c <the adapter's installer>` with `HOME=/home/ann` in `env`, once

#### Scenario: Pipeline: The node's program is taken out of the image
- **GIVEN** a machine and a stack in memory, and a `.env` whose `DUQ_IMAGE` is `registry.example/duq:1`
- **WHEN** the installer reaches the step `Node` in the install directory `/opt/duq`
- **THEN** the machine was asked to copy `duq-node` of `registry.example/duq:1` to `/opt/duq/duq-node`, before it was
  asked to run that file, and the stack was asked no `cp`

#### Scenario: Pipeline: A deployment reads the versions through the machine
- **WHEN** a commit is pushed to `master` and the pipeline deploys it
- **THEN** the step of the deployment ends with 0 after `duq deploy` has read the commit as the version of
  `GET /health` and of `GET /nodes/<DUQ_NODE_NAME>`

## MODIFIED Requirements

### Requirement: The packages internal/provision and internal/publicaddress

`internal/provision` SHALL hold the use cases of the commands the installer runs in a container. It SHALL import
the standard library, `internal/secrets`, `internal/nodes` and `internal/engine/adapter`, and only `cmd/duq` and the
tests of `internal/engine/native` SHALL import it. `internal/publicaddress` SHALL hold `Valid(address string) bool`
on the standard library only, for `cmd/duq` and `internal/install`.

#### Scenario: Pipeline: The core does not import the installer for its own configuration
- **WHEN** the core reads `DUQ_PUBLIC_URL=https://duq.example/x`
- **THEN** it refuses the value by `publicaddress.Valid`, and no file of `cmd/duq` that runs the core imports
  `internal/install`

## ADDED Requirements

### Requirement: The use cases of internal/provision
`provision.Credential` SHALL be the one read of a channel's kept credential, for `CredentialAccepted`,
`KeepCredential` and the core. `NodeKey` SHALL keep `Key.Hash` of a `nodes.Key` under `secrets.Node` of a
`nodes.Name` and check nothing. `SignIn` SHALL ask again after a refusal.

#### Scenario: Pipeline: The core and the status read the channel's credential by one function
- **GIVEN** a store in memory without a credential of the default channel, and then with one
- **WHEN** `duq credential --status` and the core are each called through the program's function
- **THEN** without a credential the status answers no and the core ends with
  `duq: the channel <name> has no credential; run the install command on the server`; with one the status asks the
  platform about it and the core builds its channel from it
