## Why

Two defects of the installer were observed on the production installation, and no change holds them.

- The install command of `README.md` was run on a server that already had a Compose project named `duq`, started
  from another directory by another stack. `deploy/.env.example` holds `COMPOSE_PROJECT_NAME=duq`, the installer
  writes that value into a new `.env`, and Docker Compose knows a project by its name alone: the installation
  became part of the other project. Its first `docker compose up` recreates every container of the other stack
  whose service has a name of Duq's stack (`postgres`, `duq`, `engine`, `edge`) from Duq's definition, and reports
  the rest as orphans.
- A program that `docker compose run` starts on a terminal finds, in its first moments, a terminal of 0 columns
  and 0 rows: Docker Compose sizes the terminal after it started the container. `duq pair` and `duq login` read
  the size once, where they start. The reader of the Claude CLI's screen that failed on it is gone
  (`claude-token-question`); what still reads that size is the pairing, which leaves its QR code out on a terminal
  it took for one without room.

## What Changes

- In an install directory without `.env`, a new installation, `duq install` reads the names of the machine's
  Compose projects before it asks anything, and ends, naming `COMPOSE_PROJECT_NAME`, when the name it would take
  is one of them. An installation that holds `.env` is installed as before.
- A dialogue the installer runs in a container is given the size of the installer's terminal as `COLUMNS` and
  `LINES`, beside `TERM`, and the screen reads a dimension the terminal reports as zero from them.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `install`: a new installation does not join a Compose project the machine already has; a dialogue in the
  container is drawn for the size of the installer's terminal.

## Requirements of open changes this change builds on

Both requirements are added, and no requirement of `openspec/specs` is modified: `pipeline-trust`, in flight,
modifies `The port Stack of the installer` and other requirements of `install`, and its text stays the latest.
The code of this change starts after `install-address` is merged: that change rewrites `internal/install/install.go`,
`config.go`, `public.go`, `switch.go`, `deploy/compose.yaml` and `deploy/.env.example`. Nothing here depends on a
line of those files as they are today: the design names its places by what they do.

## Impact

Code: `internal/install` (one function and its call, where the configuration of the install directory is read),
`internal/install/compose` (the command line of a dialogue), `internal/install/screen` (`Measure`), `cmd/duq`
(the one line that builds `compose.Stack`). Tests: `internal/install`, `internal/install/screen`,
`internal/install/compose`, `test/compose`. `AGENTS.md`: the rows of `internal/install/compose` and
`internal/install/screen`.

Stored: nothing. No table, no secret, no file and no variable is added. `COMPOSE_PROJECT_NAME` stays the one
place of the project's name, in `.env`, with its value of `deploy/.env.example`.

Dependencies: none added, none removed.

Deliberately absent:

- No name chosen by the installer when the default one is taken, and no question about it: the name is in the
  names of the containers and the volumes the owner works with, and the owner gives it.
- No check of an installation that holds `.env`: the installer wrote that file before it ran the first command of
  its stack, so a project of that name is its own. A project of the machine is not compared by its configuration
  file.
- No look at volumes or networks: Docker Compose lists a project by its containers. A project whose containers
  were all removed and whose volumes remain is not seen.
- No wait for the terminal's size, no timer, no retry, and no change of the size of a terminal from inside the
  container.
- Nothing for a vendor's CLI: it reads its terminal itself, and Duq draws nothing of its screen
  (`signin-native-screens`).
- No change of `deploy/compose.yaml`, `deploy/.env.example`, `scripts/install.sh` or `README.md`.
