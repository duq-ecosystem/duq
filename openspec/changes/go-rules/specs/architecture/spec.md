## ADDED Requirements

### Requirement: Every goroutine has a waiter

A goroutine the core or a runtime's process starts SHALL be waited for by the value that started it before that
value's close returns.

#### Scenario: Pipeline: The core's stop waits for a sign-in under way

- **WHEN** the sign-ins are closed while a sign-in runs
- **THEN** the close returns only after that sign-in ended

#### Scenario: Pipeline: A closed process logs nothing later

- **WHEN** a runtime's process is closed
- **THEN** the reader of its standard error has ended before the close returns

### Requirement: No panic outside main

Code outside a `main` package SHALL NOT call `panic`.

#### Scenario: Pipeline: The linter refuses a panic outside main

- **WHEN** the linter runs
- **THEN** it refuses a call of `panic` outside `cmd` and tests

### Requirement: A refusal is not an empty value

A function that may refuse SHALL say so by a result of its own.

#### Scenario: Pipeline: A refused credential is told apart from an accepted one

- **WHEN** a channel's credential is checked and refused
- **THEN** the check returns that it is refused with the reason, and an accepted one returns that it is accepted

#### Scenario: The owner is answered after the rules are kept

- **WHEN** the new version is deployed and the owner asks for a tool of a connected server and approves its card
- **THEN** Duq answers with the tool's result
