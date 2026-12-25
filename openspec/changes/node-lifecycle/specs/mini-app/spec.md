## ADDED Requirements

### Requirement: The owner manages the node lifecycle in the client

`ClientService` SHALL expose `CreateNodeInvite`, `RenameNode`, `UpgradeNode`, and `RemoveNode`, and `NodeStatus` SHALL include `local` and `upgradable`. The Mini App SHALL allow creating a one-command install invite from `Nodes` (`+ Add`), and inspecting a node to rename it, trigger a remote upgrade, generate a reinstall command, or remove a non-local node after confirmation.

#### Scenario: Pipeline: ClientService manages node invite, rename, upgrade, and removal
- **GIVEN** `client.Handler` wired with `NodeActions`
- **WHEN** `CreateNodeInvite`, `RenameNode`, `UpgradeNode`, and `RemoveNode` are called
- **THEN** each delegates to `NodeActions` and returns the resulting invite, status, or target version
