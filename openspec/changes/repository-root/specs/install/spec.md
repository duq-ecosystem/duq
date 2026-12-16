## MODIFIED Requirements

### Requirement: One install command sets Duq up

`README.md` SHALL state one install command. It runs `scripts/install.sh` of the repository, fetched from
`https://raw.githubusercontent.com/duq-ecosystem/duq/master/scripts/install.sh`, which SHALL refuse to run without
root rights or without Docker, and otherwise SHALL leave Duq installed in the install directory and running: the stack
healthy, the node connected, the owner greeted.

#### Scenario: Install script installs Duq on the production server
- **WHEN** the install command of `README.md` is run as root on the production server
- **THEN** the stack is healthy, the owner has received the greeting in Telegram, and a message `hello` of the owner
  is answered
- **AND** `GET /nodes/server` answers with the revision of the installed image
- **AND** a second run of the install command exits with 0 and leaves `.env` unchanged

#### Scenario: Install script refuses a user other than root
- **WHEN** `scripts/install.sh` is run by a user other than root
- **THEN** it exits with a non-zero status and prints `install: run as root`

#### Scenario: Install script refuses a machine without Docker
- **WHEN** `scripts/install.sh` is run where no `docker` program is found
- **THEN** it exits with a non-zero status and prints `install: Docker with the Compose plugin is required`

#### Scenario: Install script and example configuration name one image
- **WHEN** the default image of `scripts/install.sh` is compared with `DUQ_IMAGE` of `deploy/.env.example`
- **THEN** they are equal
