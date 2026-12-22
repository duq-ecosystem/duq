## ADDED Requirements

### Requirement: The error that ends a program is one line

`duq` and `duq-node` SHALL print the error that ends them to standard error as the one line `<program>: <error>`,
with each run of white space of the error, a line break included, as one space. An error that ends `duq` silently
SHALL print nothing, as before.

#### Scenario: Pipeline: An error of several lines ends the node with one line

- **WHEN** `duq-node` is run with a command whose name holds a line break and a tab
- **THEN** it exits with 1, and standard error is the one line `duq-node: unknown command: ` followed by the name
  with one space in place of the line break and the tab

#### Scenario: Pipeline: An error of several lines ends the core with one line

- **WHEN** `duq` is run with a command whose name holds a line break and a tab
- **THEN** it exits with 1, and standard error is the one line `duq: unknown command: ` followed by the name with
  one space in place of the line break and the tab
