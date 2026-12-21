## ADDED Requirements

### Requirement: A failure of a step stays in its step

The first error of a step's tools SHALL be kept with the step and taken with its parts. An error of a tool that ends
after its step ended SHALL be logged and SHALL NOT fail a later step. An adapter SHALL name the exit of its runtime
only for an error of its connection.

#### Scenario: Pipeline: A late error of a tool does not fail the next step

- **WHEN** a tool of one step returns an error after the next step started
- **THEN** the next step takes no error

#### Scenario: Pipeline: A step's tools are called with the arguments journaled

- **WHEN** the model calls a tool with blank arguments on the native engine
- **THEN** the provider is called with the empty object the step's tool part holds

### Requirement: A runtime's standard error has no bound of a line

A line of a runtime's standard error of any length SHALL be read and logged, and SHALL NOT close the reading.

#### Scenario: Pipeline: A long line of standard error is read whole

- **WHEN** a runtime writes a line longer than 64 KiB to its standard error and then another line
- **THEN** both lines are logged

#### Scenario: A tool answers after its approval on a vendor's runtime

- **WHEN** the owner asks for a tool of a connected server on the engine of a vendor's CLI and approves its card
- **THEN** Duq answers with the tool's result
