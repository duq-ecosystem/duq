## ADDED Requirements

### Requirement: A switch run again starts the stack

`duq switch` to the engine `.env` already names SHALL leave `.env` as it is and start the stack, so that a switch whose
stack did not start goes on when it is run again. It SHALL print `Engine: <name>` only once the stack has started.

#### Scenario: A switch to the engine that runs starts nothing anew
- **GIVEN** the production installation on an engine
- **WHEN** `duq switch` to that engine is run on the server
- **THEN** it exits with 0 and prints `Engine: <name>` last, and the containers of the stack are those of before

#### Scenario: Pipeline: A switch to the engine of the installation starts the stack alone
- **GIVEN** an install directory whose `.env` holds the engine `claude`
- **WHEN** the installation is switched to `claude`
- **THEN** the stack is started, and `.env` is as it was

#### Scenario: Pipeline: A switch whose stack did not start goes on when it is run again
- **GIVEN** an installation on `claude` whose stack fails to start with `boom`
- **WHEN** it is switched to `native` twice
- **THEN** each switch started the stack and fails with `boom`, and `Engine: native` is not printed
