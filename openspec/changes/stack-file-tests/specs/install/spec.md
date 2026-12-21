## ADDED Requirements

### Requirement: One install command sets Duq up, verified on the stack

`README.md` SHALL state one install command. It runs `install.sh`, which SHALL refuse to run without root rights or
without Docker, and otherwise SHALL leave Duq installed in the install directory and running: the stack healthy, the
node connected, the owner greeted. On success `install.sh` SHALL print nothing of its own: the image is pulled with
`docker pull --quiet`, and the output is that of `duq install`.

#### Scenario: Install script installs Duq on the production server
- **WHEN** the install command of `README.md` is run as root on the production server
- **THEN** the stack is healthy, the owner has received the greeting in Telegram, and a message `hello` of the owner
  is answered
- **AND** `GET /nodes/server` answers with the revision of the installed image
- **AND** a second run of the install command exits with 0 and leaves `.env` unchanged

#### Scenario: Install script refuses a user other than root
- **WHEN** `install.sh` is run by a user other than root
- **THEN** it exits with a non-zero status and prints `install: run as root`

#### Scenario: Install script refuses a machine without Docker
- **WHEN** `install.sh` is run where no `docker` program is found
- **THEN** it exits with a non-zero status and prints `install: Docker with the Compose plugin is required`

## REMOVED Requirements

### Requirement: One install command sets Duq up

**Reason**: its scenario read the text of a file of the stack in a test; the owner wants no test of the deployment files.

**Migration**: the requirement `One install command sets Duq up, verified on the stack` keeps every other scenario.
