## ADDED Requirements

### Requirement: A deployment asks the installation before it replaces anything

After it pulled the commit's image and before it replaces anything of the install directory, `duq deploy` SHALL ask
the installation whether the store of secrets keeps the channel's credential, whether an owner is paired and whether
the engine is signed in. When one answers no it SHALL fail with `the installation needs its owner (credential kept:
<true|false>, owner paired: <true|false>, engine signed in: <true|false>): run the install command on a terminal`,
changing nothing.

#### Scenario: A deployment over a signed-out engine replaces nothing
- **GIVEN** the production installation on the commit `H`, switched in the chat to an engine with a runtime that is
  signed out
- **WHEN** the job `release` of a later commit of `master` runs
- **THEN** its step `Deploy` fails, and the last line of its standard error is `duq: the installation needs its owner
  (credential kept: true, owner paired: true, engine signed in: false): run the install command on a terminal`
- **AND** `duq`, `compose.yaml` and `.env` of the install directory are the files of before, and `GET /health`
  reports `H`
- **AND** after the owner switched back to the signed-in engine, the job run again deploys its commit

#### Scenario: Pipeline: An installation that needs its owner is refused with nothing replaced
- **GIVEN** an installation on an engine with a runtime, and a stack in memory whose status of `login` is no
- **WHEN** `install.Unattended` is asked
- **THEN** it returns `the installation needs its owner (credential kept: true, owner paired: true, engine signed in:
  false): run the install command on a terminal`, the stack was asked the status of `credential` and of `pair` in
  the service `duq` and of `login` in the service `engine` and nothing else, and `.env` is unchanged

#### Scenario: Pipeline: An installation that needs nobody may be installed without a terminal
- **GIVEN** an installation on an engine without a runtime, and a stack in memory whose statuses are yes
- **WHEN** `install.Unattended` is asked
- **THEN** it returns no error, and the status of `login` was asked in the service `duq`

#### Scenario: Pipeline: A question that cannot be asked ends with its error
- **GIVEN** a stack in memory whose status of `credential` is an error, and then an engine that is no adapter
- **WHEN** `install.Unattended` is asked
- **THEN** it returns that error, and for the engine an error that names it

#### Scenario: Pipeline: A deployment that asked the installation first deploys its commit
- **GIVEN** the production installation deployed by a `duq deploy` that asks the installation first
- **WHEN** the merge queue pushes a commit `H` to `master`
- **THEN** the step `Deploy` of the job `release` is green, and `GET /health` reports `H`
