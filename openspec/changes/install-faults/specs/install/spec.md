## ADDED Requirements

### Requirement: A new installation does not join a Compose project of the machine

In an install directory without `.env`, `duq install` SHALL read the names of the machine's Compose projects by
`docker compose ls --all --quiet`, in the step `Compose project`, before it asks, writes `.env` or runs anything
in a stack. When `COMPOSE_PROJECT_NAME` of the new installation is one of them, it SHALL end with
`COMPOSE_PROJECT_NAME: the Compose project <name> already exists on this machine; run the install command with
COMPOSE_PROJECT_NAME set to another name`.

#### Scenario: The install command does not enter a project the machine already has
- **GIVEN** the production server, whose installation is the Compose project `P`, and the identifiers of the
  containers of `P`
- **WHEN** the install command of `README.md` is run with `DUQ_DIR` set to an empty directory and
  `COMPOSE_PROJECT_NAME=P`
- **THEN** the terminal shows `✗ Compose project` and
  `duq: COMPOSE_PROJECT_NAME: the Compose project P already exists on this machine; run the install command with
  COMPOSE_PROJECT_NAME set to another name`, asks nothing, the directory holds no `.env`, and the containers of `P`
  have the identifiers they had

#### Scenario: An upgrade stays in the project of its installation
- **GIVEN** the production installation
- **WHEN** the install command of `README.md` is run again
- **THEN** the terminal shows no line `Compose project` and ends with `Duq is installed.`

#### Scenario: Pipeline: A new installation under a taken project name is refused before a question
- **GIVEN** an empty install directory, and a stack in memory that answers `ls --all --quiet` with the lines
  `other` and `duq`
- **WHEN** the installer runs with nothing of `COMPOSE_PROJECT_NAME` in its environment
- **THEN** it fails with an error that holds `COMPOSE_PROJECT_NAME` and `the Compose project duq already exists`,
  the screen was asked no question, the directory holds no `.env`, and the stack was asked `ls --all --quiet` and
  nothing else

#### Scenario: Pipeline: A new installation under a free project name is installed
- **GIVEN** an empty install directory, and a stack in memory that answers `ls --all --quiet` with the line `duq`
- **WHEN** the installer runs with `COMPOSE_PROJECT_NAME=duq2` in its environment
- **THEN** it ends without an error and `.env` holds `COMPOSE_PROJECT_NAME=duq2`

#### Scenario: Pipeline: A name that only begins like a project's is free
- **GIVEN** an empty install directory, and a stack in memory that answers `ls --all --quiet` with the line
  `duq-old`
- **WHEN** the installer runs with nothing of `COMPOSE_PROJECT_NAME` in its environment
- **THEN** it ends without an error and `.env` holds `COMPOSE_PROJECT_NAME=duq`

#### Scenario: Pipeline: An installation that holds its configuration does not read the projects
- **GIVEN** an install directory whose `.env` holds every variable, and a stack in memory
- **WHEN** the installer runs
- **THEN** the stack was not asked `ls`, and the installer ends without an error

#### Scenario: Pipeline: The real Compose keeps the containers of the project that was not entered
- **GIVEN** a Compose project `P` started on the real Docker Compose from a directory of the test, with one
  service named `postgres`, and the identifier of its container
- **WHEN** `duq install` runs in an empty directory with `COMPOSE_PROJECT_NAME=P` in its environment
- **THEN** it exits with a non-zero status and an error that names `P`, the container of `postgres` of `P` has the
  identifier it had, and `docker compose ls --all` names for `P` the one configuration file it named

### Requirement: The QR code of the pairing follows the size the terminal reports

On a terminal that shows colours, the pairing SHALL draw the QR code of its link under the hint line for the size
Bubble Tea tells the program of the wait each time the terminal reports one, at its start and at every change, and
SHALL draw it when that size has room for it. No size read once where `duq pair` starts, and no variable `COLUMNS`
or `LINES` given by the installer, SHALL decide it. A pairing in a container that Docker Compose sized after it
started SHALL thus show the QR code.

#### Scenario: A clean installation shows the QR code of the pairing
- **GIVEN** the production server without an installation, and the install command on a colour terminal of at
  least 100 columns and 40 rows
- **WHEN** the installer reaches the pairing
- **THEN** the QR code of the pairing link is drawn under the hint line

#### Scenario: Pipeline: The QR code of the pairing follows the size of the terminal
- **GIVEN** the wait of a pairing on a colour terminal
- **WHEN** its program is told a terminal of 0 columns and 0 rows, then one of 120 columns and 40 rows
- **THEN** it draws no QR code for the first, and the QR code of the link for the second
