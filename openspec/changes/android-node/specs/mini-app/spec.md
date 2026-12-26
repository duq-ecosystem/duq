# mini-app Delta

## ADDED Requirements

### Requirement: Mini App displays Android install link and formats Android node versions
`AddNodeScreen` SHALL display `android_install_url` returned by `CreateNodeInviteResponse` with a copy action alongside Linux and Windows install commands, and `formatNodeVersion` SHALL format `android-<rev>` versions concisely without prepending `v`.

#### Scenario: Pipeline: AddNodeScreen renders and copies Android install link
- **GIVEN** `CreateNodeInviteResponse` with `install_command`, `windows_install_command`, and `android_install_url`
- **WHEN** the user creates a node invite in `AddNodeScreen` and clicks the Android copy button
- **THEN** the Android install URL is shown and `navigator.clipboard.writeText` receives `android_install_url`
