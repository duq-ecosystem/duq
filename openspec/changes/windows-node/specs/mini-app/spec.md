## ADDED Requirements

### Requirement: Mini App displays Linux and Windows install commands for new nodes
`AddNodeScreen` SHALL display both the Linux (`sh`) and Windows (`PowerShell`) one-command install snippets returned by `CreateNodeInviteResponse` with copy actions.

#### Scenario: Pipeline: AddNodeScreen renders and copies Windows PowerShell install command
- **GIVEN** `CreateNodeInviteResponse` with both `install_command` and `windows_install_command`
- **WHEN** the user creates a node invite in `AddNodeScreen` and clicks the Windows copy button
- **THEN** both commands are shown and `navigator.clipboard.writeText` receives `windows_install_command`
