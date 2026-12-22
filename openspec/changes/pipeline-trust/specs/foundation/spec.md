## MODIFIED Requirements

### Requirement: A push to master reaches production within two minutes
The pipeline of a push to `master` SHALL be two jobs, one after the other, each of plain sequential steps: `check`,
then `release`. The job `check` SHALL be stopped and fail the moment it has run for two minutes, counted from the
moment a runner took it; it holds the checks and the publication. The pipeline of `master` SHALL NOT build the CI
environment image: a push whose image does not exist SHALL fail at once and say that the change goes to a branch
first.

#### Scenario: Pipeline: a push to master stays within the limit
- **WHEN** a commit is pushed to `master`
- **THEN** the job `check`, every check and the publication included, completes within two minutes of the moment a
  runner took it, and the job `release` then deploys the commit within its own two minutes

#### Scenario: Pipeline: a push to master without its environment image fails at once
- **WHEN** a commit whose CI environment image does not exist is pushed to `master`
- **THEN** the step `Environment` fails with `the CI environment image of these inputs is not built: push the change to a branch first`

### Requirement: A green master is deployed and verified
After the image of commit `H` is published, and only while `H` is the head of `master`, the pipeline SHALL deploy
it by running `duq deploy H` on the production server, and SHALL verify there that `GET /health` and
`GET /nodes/<DUQ_NODE_NAME>` return 200 with `version` equal to `H`. The deployment SHALL be the first step of the
job `release`, after the checkout. The run SHALL fail when a step or a verification fails. Deployments SHALL NOT
overlap.

#### Scenario: Pipeline: green push is deployed
- **WHEN** a commit with hash `H` is pushed to `master`, its checks pass, and it is still the head of `master`
- **THEN** the step `Deploy` of the job `release` is green
- **AND** on the production server `GET /health` and `GET /nodes/<DUQ_NODE_NAME>` both report `"version":"H"`

### Requirement: Node install fails loudly
`duq-node install` SHALL exit with 1 and end standard error with the line `duq-node: <cause>`, calling no
`systemctl`, when `--env-file` is absent, relative, no regular file or unreadable (the cause is the system's error),
when a flag is unknown, when an argument follows the flags, or when the unit cannot be written, which leaves no file.
A failed `systemctl` call SHALL end it the same way after that call's standard error; the cause holds the call's
arguments, and no later call is made.

#### Scenario: Install with a relative path
- **WHEN** `duq-node install --env-file .env --unit-dir <dir>` is run
- **THEN** the exit code is 1, no unit file is written, and `systemctl` is not called
- **AND** standard error is `duq-node: --env-file must be an absolute path: .env`

#### Scenario: Install with a missing environment file
- **WHEN** `duq-node install --env-file /nonexistent/.env --unit-dir <dir>` is run
- **THEN** the exit code is 1, no unit file is written, and `systemctl` is not called
- **AND** standard error is `duq-node: stat /nonexistent/.env: no such file or directory`

#### Scenario: Pipeline: Install with an environment file that is a directory
- **GIVEN** a directory at an absolute path
- **WHEN** `duq-node install --env-file <path> --unit-dir <dir>` is called through the program's function
- **THEN** it returns 1, standard error is `duq-node: --env-file is not a regular file: <path>`, and no unit file is
  written

#### Scenario: Install without the flag
- **WHEN** `duq-node install` is run with no flags
- **THEN** the exit code is 1 and standard error is `duq-node: --env-file is required`

#### Scenario: Install with an unknown flag
- **WHEN** `duq-node install --bogus` is run
- **THEN** the exit code is 1 and standard error is `duq-node: flag provided but not defined: -bogus`

#### Scenario: Install with an extra argument
- **GIVEN** an existing environment file at an absolute path
- **WHEN** `duq-node install --env-file <path> --unit-dir <dir> extra` is run
- **THEN** the exit code is 1, standard error is `duq-node: unexpected argument: extra`, and no unit file is written

#### Scenario: Install into a missing unit directory
- **GIVEN** an existing environment file at an absolute path
- **WHEN** `duq-node install --env-file <path> --unit-dir /nonexistent-dir` is run
- **THEN** the exit code is 1, standard error contains `/nonexistent-dir`, and `systemctl` is not called

#### Scenario: Install when the unit cannot replace its target
- **GIVEN** an existing environment file at an absolute path and a unit directory that holds only a non-empty
  directory named `duq-node.service`
- **WHEN** `duq-node install --env-file <path> --unit-dir <dir>` is run
- **THEN** the exit code is 1, standard error starts with `duq-node: `, and `systemctl` is not called
- **AND** the unit directory still holds only the directory `duq-node.service`

#### Scenario: Install when systemctl fails
- **GIVEN** a machine on which `systemctl daemon-reload` fails
- **WHEN** `duq-node install --env-file <path> --unit-dir <dir>` is run
- **THEN** the exit code is 1 and no `systemctl` call follows the failed one
- **AND** standard error is the standard error of the failed call followed by the line
  `duq-node: systemctl daemon-reload: <exit status>`

### Requirement: The commands of duq are one table
Every command of `duq` SHALL be one row of one table: its name and a function of the context and the arguments
after the name. The exit status SHALL be 0 without an error, the code of an error that carries one (3 for a
`--status` that answers no; 2 for a `--status` that cannot tell, for `switch` and `deploy` given wrong arguments; 130
for an interrupt, that of a `--status` included), and 1 otherwise; a `--status` that answers no SHALL print nothing.

#### Scenario: Pipeline: A flag a command does not have is refused
- **WHEN** `duq pair --bogus` is called through the program's function
- **THEN** it returns 1 and standard error is `duq: flag provided but not defined: -bogus`

#### Scenario: Pipeline: A status that answers no ends with 3
- **GIVEN** an identity in memory without an owner
- **WHEN** `duq pair --status` is called through the program's function
- **THEN** it returns 3 and has written nothing to standard output or standard error

## ADDED Requirements

### Requirement: The limit of the checks stops no deployment
The step `Deploy` SHALL be the first step of the job `release`, which runs after a green job `check`, one at a time,
with a limit of two minutes of its own; the job `check` SHALL deploy nothing. A deployment SHALL be safe to repeat:
one that is stopped leaves each file of the installation whole, the old one or the new one, and the next
deployment, of that commit or of a later one, SHALL bring the installation to its commit.

#### Scenario: Pipeline: A push whose checks are stopped by the limit deploys nothing
- **WHEN** the job `check` of a push to `master` is stopped at two minutes
- **THEN** no step `Deploy` of that run has started, and `GET /health` of production answers with the commit it had

#### Scenario: Pipeline: A deployment run again leaves production on its commit
- **GIVEN** a run of `master` whose job `release` deployed the commit `H`
- **WHEN** that job is run again
- **THEN** its step `Deploy` ends green, and `GET /health` and `GET /nodes/<name>` of production answer with `H`

### Requirement: The pipeline checks a merge group
The pipeline SHALL run for the event `merge_group` as for a pull request: every check of the job `check`, on the
commit of the group, with the limit of a pull request, the message contract checked against the group's base,
`merge_group.base_sha`. Such a run SHALL publish nothing and deploy nothing: the push to `master` that the queue
makes runs the pipeline of `master`. The workflow `environment` SHALL NOT run for a branch `gh-readonly-queue/**`.

#### Scenario: Pipeline: A merge group is checked and neither published nor deployed
- **GIVEN** a merge queue on `master` that requires the check `check`
- **WHEN** a pull request is added to the queue
- **THEN** a run of the event `merge_group` runs the job `check` on the commit of the branch
  `gh-readonly-queue/master/…`, with the step `Publish` and the job `release` skipped, and the check is reported
  on that commit
- **AND** no run of the workflow `environment` exists for that branch, and the push to `master` that the queue then
  makes starts the run of `master`, which publishes and deploys

### Requirement: A test starts the services beside the core on the real Docker Compose
A test of `test/compose` SHALL start Postgres and the service `engine` of `deploy/compose.yaml` on the real Docker
Compose, with the image of the commit, wait by `docker compose up --wait` until both are healthy, and remove the
project with its volumes. It SHALL start no other service, SHALL run no `duq deploy` and SHALL read the text of no
file of the stack.

#### Scenario: Pipeline: The services beside the core become healthy on the real Docker Compose
- **GIVEN** a directory with `compose.yaml` and a `.env` made of `.env.example` with the image of the commit, an
  engine adapter with a runtime and an executable file as `DUQ_ENGINE_RUNTIME`
- **WHEN** `docker compose up -d --wait postgres engine` is run there
- **THEN** it exits with 0, `docker compose ps --format json` shows the two services healthy, and
  `docker compose down --volumes` leaves no container and no volume of the project

### Requirement: The integration tests start no reaper
The tests of `test/integration` SHALL start their Postgres without the reaper container of the test library: the run
itself stops the container it started when it ends. A run of the tests SHALL pull no image that the repository does
not name by digest, on a developer's machine as in the pipeline.

#### Scenario: Pipeline: The tests pull no image the repository does not pin
- **WHEN** the pipeline runs the step `Tests` on a runner
- **THEN** the log of the step names no image `testcontainers/ryuk`, under any registry, and every image it names
  as pulled is one the repository names with `@sha256:`

### Requirement: The programs and the installer share their names
`internal/programs` SHALL be the one place of what `duq`, `duq-node` and the installer that starts them agree on:
the names of the commands the installer runs (`credential`, `pair`, `login`, `node`, `install`, `switch`), the flags
`--status`, `--name` and `--env-file`, the exit statuses `StatusNo` (3) and `StatusInterrupted` (130), and the paths
`/health` and `/nodes/<name>`. It SHALL import nothing of this module, and no other package SHALL write one of them
as a literal.

#### Scenario: Pipeline: The installer asks a status the program answers
- **GIVEN** the image of the commit and an install directory without a kept credential, on the real Docker Compose
- **WHEN** `duq install` runs there without a terminal and with an empty standard input
- **THEN** it fails with `no answer to the question` of the channel's credential, and not with an error of a status
  command
