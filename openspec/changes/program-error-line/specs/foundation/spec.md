## ADDED Requirements

### Requirement: An error that ends a program is told on one line

`duq` and `duq-node` SHALL tell an error that ends them as one line of the standard error, `<program>: <error>`, with
each run of the error's white space, its line breaks included, told as one space. One function of
`internal/programs` SHALL write that line for both programs.

#### Scenario: Pipeline: An error of several lines is told on one line

- **WHEN** the error `connection refused`, a line break, a tab and `dial tcp: no route` ends the program `duq-node`
- **THEN** the standard error is the one line `duq-node: connection refused dial tcp: no route`

#### Scenario: Pipeline: Every wrong variable of the core is told on one line

- **WHEN** the core starts with three wrong variables, each named on a line of its own in one error
- **THEN** it exits with 1, and the standard error is one line that starts with `duq: ` and names the three
