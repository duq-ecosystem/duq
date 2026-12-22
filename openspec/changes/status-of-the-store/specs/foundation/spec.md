## MODIFIED Requirements

### Requirement: A deployment asks the installation before it replaces anything

After it pulled the commit's image and before it replaces anything of the install directory, `duq deploy` SHALL read
what Duq keeps: a credential of the channel, a paired owner and, for an engine whose adapter keeps one, the sign-in.
It SHALL ask no system outside Duq. When one is not kept it SHALL fail with `the installation needs its owner
(credential kept: <true|false>, owner paired: <true|false>, sign-in kept: <true|false>): run the install command on a
terminal`, without the last part for an engine that keeps no sign-in, changing nothing.

#### Scenario: A deployment over a signed-out engine replaces nothing
- **GIVEN** the production installation on the commit `H`, switched in the chat to the engine `claude`, whose token
  is not kept
- **WHEN** the job `release` of a later commit of `master` runs
- **THEN** its step `Deploy` fails, and the last line of its standard error is `duq: the installation needs its owner
  (credential kept: true, owner paired: true, sign-in kept: false): run the install command on a terminal`
- **AND** `duq`, `compose.yaml` and `.env` of the install directory are the files of before, and `GET /health`
  reports `H`
- **AND** after the owner switched back to the signed-in engine, the job run again deploys its commit

#### Scenario: Pipeline: An installation that needs its owner is refused with nothing replaced
- **GIVEN** an installation on an engine with a runtime that keeps its sign-in, and a stack in memory whose status of
  `login` is no
- **WHEN** the question of a deployment is asked
- **THEN** it returns `the installation needs its owner (credential kept: true, owner paired: true, sign-in kept:
  false): run the install command on a terminal`, the stack was asked `--status` of `credential` and of `pair` in the
  service `duq` and of `login` in the service `engine` and nothing else, and `.env` is unchanged

#### Scenario: Pipeline: An installation that needs nobody may be installed without a terminal
- **GIVEN** an installation on an engine without a runtime, and a stack in memory whose statuses are yes
- **WHEN** the question of a deployment is asked
- **THEN** it returns no error, and the status of `login` was asked in the service `duq`

#### Scenario: Pipeline: A question that cannot be asked ends with its error
- **GIVEN** a stack in memory whose status of `credential` is an error, and then an engine that is no adapter
- **WHEN** the question of a deployment is asked
- **THEN** it returns that error, and for the engine an error that names it

#### Scenario: Pipeline: A run without a terminal does not ask an engine that keeps no sign-in
- **GIVEN** an installation on an engine whose adapter keeps nothing of its sign-in, and a stack in memory whose
  status of `login` is no
- **WHEN** the question of a deployment is asked, and again with a status of `pair` that is no
- **THEN** the first returns no error, the stack asked `--status` of `credential` and of `pair` and nothing else, and
  the second returns `the installation needs its owner (credential kept: true, owner paired: false): run the install
  command on a terminal`

#### Scenario: Pipeline: A deployment that asked the installation first deploys its commit
- **GIVEN** the production installation deployed by a `duq deploy` that reads `--status` alone
- **WHEN** the merge queue pushes a commit `H` to `master`
- **THEN** the step `Deploy` of the job `release` is green, and `GET /health` reports `H`
