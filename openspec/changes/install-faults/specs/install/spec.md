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

### Requirement: A dialogue in the container is drawn for the size of the installer's terminal

On a terminal, `Stack.Dialogue` SHALL give the one-off container the columns and the rows of the installer's
terminal as `COLUMNS` and `LINES`, beside `TERM`. `screen.Measure` SHALL take the size the terminal reports and,
for a dimension it reports as zero, that of `COLUMNS` or `LINES` of the environment it is given, as Bubble Tea
reads a size. A screen of Duq in a container that Docker Compose started before it sized the terminal SHALL thus
be drawn for the installer's terminal.

#### Scenario: A clean installation shows the QR code of the pairing
- **GIVEN** the production server without an installation, and the install command on a colour terminal of at
  least 100 columns and 40 rows
- **WHEN** the installer reaches the pairing
- **THEN** the QR code of the pairing link is drawn under the hint line

#### Scenario: Pipeline: A terminal that reports no size is measured by COLUMNS and LINES
- **WHEN** the size of a terminal is read for a terminal that reports 0 columns and 0 rows with `COLUMNS=120` and
  `LINES=40` in the environment, for one that reports 100 and 30 with the same environment, and for one that
  reports 0 and 0 with neither variable
- **THEN** the sizes are 120 by 40, 100 by 30, and 0 by 0

#### Scenario: Pipeline: A dialogue's container is given the size of the installer's terminal
- **WHEN** the command line of a dialogue is built for a terminal of 120 columns and 40 rows, and for no terminal
- **THEN** the first holds `-e TERM -e COLUMNS=120 -e LINES=40` before the service, and the second holds `-T` and
  names neither `COLUMNS` nor `LINES`
