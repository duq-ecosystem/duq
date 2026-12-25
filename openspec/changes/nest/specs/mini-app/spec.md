## MODIFIED Requirements

### Requirement: The owner manages the node lifecycle in the client

`ClientService` SHALL expose `CreateNodeInvite`, `RenameNode`, `UpgradeNode`, and `RemoveNode`, and `GetStatusResponse` SHALL include `NestStatus` (`connected`, `version`). `Nodes` and `NodeActions` SHALL manage paired client devices exclusively (no server `local` node), while `EngineScreen` displays the server's `Nest` status and `HomeScreen` surfaces an alert if `Nest` is offline.

#### Scenario: Pipeline: ClientService manages node invite, rename, upgrade, and removal
- **GIVEN** `client.Handler` wired with `NodeActions`
- **WHEN** `CreateNodeInvite`, `RenameNode`, `UpgradeNode`, and `RemoveNode` are called
- **THEN** each delegates to `NodeActions` and returns the resulting invite, status, or target version
