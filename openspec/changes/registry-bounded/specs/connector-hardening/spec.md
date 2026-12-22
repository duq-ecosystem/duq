## ADDED Requirements

### Requirement: The registry's answer is bounded

The client of the registry SHALL read at most `DUQ_CONNECTORS_BODY_LIMIT` bytes of an answer of the registry, and
SHALL fail a request whose answer is longer with the error
`the registry answered with more than <n> bytes: the answer is longer than Duq reads`, in which `errors.Is` finds
`ErrTooLarge`.

#### Scenario: Pipeline: An answer of the registry past the bound fails the request
- **GIVEN** a client of the registry with the bound of 100 bytes, and a registry whose answers are longer
- **WHEN** the registry is searched, and a server is asked of it by name
- **THEN** each returns no entry and the error
  `the registry answered with more than 100 bytes: the answer is longer than Duq reads`, and `errors.Is` finds
  `ErrTooLarge` in it
