## ADDED Requirements

### Requirement: A port holds only what the application asks

The packages `internal/engine` and `internal/channel` SHALL declare only what `internal/agent` asks of an engine and
of a channel. What an adapter declares to the composition root and the installer SHALL lie in a package below the
port that the application does not import.

#### Scenario: Pipeline: The application cannot import what an adapter declares

- **WHEN** the linter runs
- **THEN** it refuses an import of `internal/engine/adapter` or `internal/channel/adapter` in `internal/agent`

#### Scenario: Pipeline: The summary block is in the request

- **WHEN** the agent runs a step of a conversation that has a summary
- **THEN** the request's summary is the block `<conversation_summary>` holding the summary

### Requirement: The inner packages reach nothing of the machine

The entities, the ports and the applications SHALL NOT import `net`, `net/http`, `os`, `os/exec`, `database/sql` or
`syscall`. An engine adapter SHALL be imported only by `internal/engine/registry`.

#### Scenario: Pipeline: The linter refuses the machine in an inner package

- **WHEN** the linter runs
- **THEN** it refuses those imports in `internal/dialog`, every port, `internal/agent`, `internal/approval`,
  `internal/discovery` and `internal/connectors/manager`, and an import of an engine adapter elsewhere than the
  registry

#### Scenario: The owner is answered and offered the engines after the ports are narrowed

- **WHEN** the owner sends a message and then `/engine`
- **THEN** Duq answers, and offers the other engines
