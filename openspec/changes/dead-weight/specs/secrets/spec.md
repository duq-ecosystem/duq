## ADDED Requirements

### Requirement: The engine's key is one row of the store
A key or a token that the sign-in of an engine hands to Duq SHALL be kept in the store under
`engine/<adapter name>`. The table `credentials` SHALL NOT exist.

#### Scenario: A clean installation keeps the engine's key in the store
- **GIVEN** the production server without an installation
- **WHEN** the owner runs the install command with the engine `native` and enters the provider's key
- **THEN** the table `secrets` holds the row `engine/native`, the database has no table `credentials`, and the
  owner's first message is answered

#### Scenario: Pipeline: The engine's credentials are one row of the store
- **GIVEN** the engine's credentials of `native` on a store that also holds `channel/telegram`
- **WHEN** `K` is saved, loaded, removed and loaded again
- **THEN** the first load returns `K`, the second reports that nothing is kept, and `channel/telegram` is unchanged

## REMOVED Requirements

### Requirement: The engine's key is kept in the store

**Reason**: its scenario `Pipeline: The schema has no table of credentials` demanded a test that a table no migration
creates is absent, which shows nothing of the code.

**Migration**: the requirement `The engine's key is one row of the store` keeps its text and every other scenario; the
absence of `credentials` is seen on the production installation.
