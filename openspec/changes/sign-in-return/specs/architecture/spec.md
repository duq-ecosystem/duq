## ADDED Requirements

### Requirement: The callback of a sign-in is the hub's

The redirect address of every installation SHALL be the project's hub's `GET /oauth/callback`, a system outside
this repository, which hands the query to the installation's wait as it was sent. The core SHALL serve no callback
and hold no HTTP of a sign-in; the manager's sign-ins SHALL take the outcome through the port `connectors.Return`
only, which `internal/connectors/hub` implements over HTTP.

#### Scenario: Pipeline: The core has no route of a sign-in
- **WHEN** the handler `Core` is asked `GET /oauth/callback` and `GET /oauth/client.json`
- **THEN** each answer is 404

#### Scenario: The owner uses the servers connected through the hub as before
- **WHEN** the owner sends `/connectors`, asks for a tool of a server connected by a sign-in through the hub and
  approves its card, and asks Duq to switch a tool of that connector off and on again
- **THEN** the connectors are listed, the tool's answer follows the approval, and the tool's state changes after
  each approval

### Requirement: The installer is an application with its ports

`internal/install` SHALL import no adapter, no adapter registry, `os/exec` and `net/http`; it SHALL reach the
terminal and Docker Compose through the ports `Screen` and `Stack` it declares. `cmd/duq` SHALL hold no use case of
the installation: a channel's credential, a node's key and the sign-in loop are the package `internal/provision`.

#### Scenario: Pipeline: The installer may start no program

- **WHEN** a file of `internal/install` imports `os/exec`, `net/http`, `internal/engine/registry` or
  `internal/channel/registry`
- **THEN** the linter refuses it

#### Scenario: The installer installs as before without an address

- **WHEN** the install command of `README.md` is run on a clean machine with the engine of a vendor's runtime, and
  then `/engine` switches to another engine and back
- **THEN** every question, line and result is as before the change but those of a public address, which are gone,
  and Duq answers the owner after each step

## REMOVED Requirements

### Requirement: The callback of a sign-in is the HTTP adapter's

**Reason**: The browser returns to the hub; `internal/api` serves no callback.
**Migration**: `The callback of a sign-in is the hub's`; what the core expects of the hub is specified by
`connector-sign-in`.

### Requirement: The installer is an application with ports

**Reason**: Its scenario of the order of the public address's two answers has no subject: the questions are gone.
**Migration**: `The installer is an application with its ports`.
