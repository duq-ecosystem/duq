## REMOVED Requirements

### Requirement: Duq greets its owner at its first start
**Reason**: The fixed greeting `Duq is installed and ready. Write to me here.`, sent once per channel after the sign-in
and recorded as `owner.greeted`, is replaced by the greeting of a version, which the model writes; the first start of
an installation is the first start on its version.
**Migration**: The greeting is the requirement `Duq greets its owner on a new version` of `version-greeting`; the
`owner.greeted` events of existing journals are read and change nothing (`Old greeting events are read`); the start
without an owner is the requirement `The core does not start without an owner` below.

## ADDED Requirements

### Requirement: The core does not start without an owner
Without an owner in the database the core SHALL NOT start, and its first start SHALL append no `owner.greeted`.

#### Scenario: Pipeline: Core without an owner does not start
- **GIVEN** a database without an owner
- **WHEN** the core starts
- **THEN** the start fails with `no owner is paired; run the install command on the server`, and the journal holds
  nothing

#### Scenario: Pipeline: The first start greets with the version
- **GIVEN** a database with an owner, an empty journal, and an engine signed in
- **WHEN** the core starts
- **THEN** the inbox holds the input of its version, and the journal holds no `owner.greeted`
