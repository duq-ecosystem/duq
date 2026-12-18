## ADDED Requirements

### Requirement: An engine without a runtime leaves no runtime's service
When the chosen engine has no runtime, the installer SHALL remove the container of the runtime's service before it
starts the stack, so that no container of it exists after the run.

#### Scenario: Switching back to an engine without a runtime removes the runtime's service
- **GIVEN** the production installation with the engine `claude`, whose runtime's service runs
- **WHEN** the install command of `README.md` is run with `DUQ_ENGINE=native`
- **THEN** no container of the service `engine` exists, and the owner's next message is answered

#### Scenario: Pipeline: The start of an engine without a runtime removes the runtime's service first
- **WHEN** the installer starts the stack for each engine adapter in turn
- **THEN** for an adapter without a runtime its first command is
  `docker compose --project-directory <dir> --profile runtime rm --stop --force engine`, and for an adapter with a
  runtime there is no such command
