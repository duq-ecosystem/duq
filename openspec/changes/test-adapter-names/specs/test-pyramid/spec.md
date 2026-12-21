## ADDED Requirements

### Requirement: A unit test outside an adapter names no adapter

A unit test whose package is not an adapter's SHALL NOT hold the name of an engine adapter or of a channel adapter.
Where the code under test builds a registered adapter, the test SHALL take the name from the registry.

#### Scenario: Pipeline: The tests of the core run on the registered adapters

- **WHEN** the unit tests run
- **THEN** the tests of the core build it with a channel and an engine taken from the registries, and pass
