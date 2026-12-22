## ADDED Requirements

### Requirement: The node's unit names its paths as systemd reads them
The unit `duq-node.service` SHALL name its two paths so that systemd reads each as the path it is: a percent sign is
written doubled, the value of `EnvironmentFile=` is the path whole and unquoted, and the executable is the one quoted
item of `ExecStart=`. A unit systemd read without a defect SHALL be kept in
`internal/node/host/testdata/odd-paths.service`, its first line naming that systemd.

#### Scenario: Pipeline: The node's unit names a path with a space and a percent sign as systemd reads it
- **GIVEN** the environment file `/opt/my duq %h/.env` and the executable `/opt/my duq %h/duq-node`
- **WHEN** the unit's text is written
- **THEN** it is the recorded unit: `EnvironmentFile=/opt/my duq %%h/.env` and
  `ExecStart="/opt/my duq %%h/duq-node"`, every other line as for any path

#### Scenario: The node installed again starts under its unit
- **GIVEN** the production installation
- **WHEN** the install command is run on the server again
- **THEN** `systemctl is-active duq-node` answers `active`, and `systemctl show -p ExecStart -p EnvironmentFiles
  duq-node` names the node's executable and the installation's `.env` as the paths they are
