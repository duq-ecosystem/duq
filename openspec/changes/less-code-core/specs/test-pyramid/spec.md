## ADDED Requirements

### Requirement: A double holds only what its contract or a consumer's test reaches

A double of a port SHALL hold no behaviour that only a test of the double itself reaches: what it does is asked by
the port's contract suite or by a test of a package that uses the port. The channel in memory SHALL record the part
of a text it is given without checking it; the rule of a part outside the text is the adapter's and is tested there.

#### Scenario: Pipeline: The doubles keep their contracts and serve their consumers as before

- **WHEN** the unit tests run: the contract suites on the doubles in memory, and the tests of the packages that use
  them
- **THEN** every one passes as before the change, and no test file of a double tests a behaviour no other test
  reaches
