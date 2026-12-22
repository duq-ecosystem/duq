## ADDED Requirements

### Requirement: The service engine runs one step at a time

The service `engine` SHALL give its engine a step only after the step before it has ended, also when the core has
cancelled that step and no longer waits for it. A step whose call ends while it waits SHALL NOT be given to the engine.

#### Scenario: Pipeline: A step waits for the end of a cancelled one
- **GIVEN** a served engine whose cancelled step takes time to end
- **WHEN** the core cancels a step and begins the next one
- **THEN** the engine is given the next step only once the cancelled one has ended, and the next step's reply arrives
