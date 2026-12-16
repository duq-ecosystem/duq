## ADDED Requirements

### Requirement: An interrupt ends the installer at a question
The installer SHALL end with a non-zero status when it receives `SIGINT` or `SIGTERM` while it waits for an answer.

#### Scenario: Ctrl-C at a question ends the installer
- **GIVEN** the install command waiting at `Is this you? [y/n]:`
- **WHEN** the owner presses Ctrl-C
- **THEN** the command ends with a non-zero status and the shell prompt returns
