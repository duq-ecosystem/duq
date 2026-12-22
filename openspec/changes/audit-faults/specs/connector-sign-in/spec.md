## ADDED Requirements

### Requirement: The wait for a renewal ends with its request

A renewal, or a removal of a sign-in, that waits for the end of another renewal SHALL end with the error of its
context once that context ends, and SHALL then have renewed and deleted nothing.

#### Scenario: Pipeline: A renewal that waits ends with its request
- **GIVEN** a renewal under way that does not end
- **WHEN** a second renewal is begun whose context ends after one second
- **THEN** after one second it returns `context deadline exceeded`, and it was given no grant
