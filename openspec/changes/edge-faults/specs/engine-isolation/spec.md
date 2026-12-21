## ADDED Requirements

### Requirement: The engine is closed after its steps

The service of a vendor's runtime SHALL close its engine only after every step it serves has returned.

#### Scenario: Pipeline: A stop waits for the step

- **WHEN** the engine's service is stopped while a step runs
- **THEN** the engine is closed after that step returned

### Requirement: No text is decided once

A reply whose answer has no text but white space SHALL fail its turn with `the engine returned no text.`, decided by
the application for every engine.

#### Scenario: Pipeline: An answer of white space fails the turn

- **WHEN** an engine's reply to a step without tool parts has the text of a line break and spaces
- **THEN** the turn fails with `the engine returned no text.`, and nothing is sent as an answer

#### Scenario: The owner is answered on the runtime's service

- **WHEN** the new version is deployed and the owner sends a message
- **THEN** Duq answers
