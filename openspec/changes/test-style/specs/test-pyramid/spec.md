## ADDED Requirements

### Requirement: A test's failure tells what was called, what came and what was wanted

A test SHALL compare in its own body and report a failed comparison with the function called, the value got and the
value wanted. It SHALL stop at a failure only when it cannot go on, and SHALL NOT panic. It SHALL compare an error
the code names by `errors.Is` or `errors.As`.

#### Scenario: Pipeline: No assertion helper is left

- **WHEN** the tests are searched for a function that takes `testing.TB` or `*testing.T` and only compares its
  arguments and fails
- **THEN** there is none

#### Scenario: Pipeline: The tests pass in any order and in parallel as before

- **WHEN** the unit tests run with `-race -count=1 -shuffle=on`
- **THEN** they pass
