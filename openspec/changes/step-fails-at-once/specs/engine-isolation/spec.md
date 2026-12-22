## MODIFIED Requirements

### Requirement: A failure of a step stays in its step

An error a step's tool returns from the core SHALL end the step at once with that error, on every engine adapter.
An error of a tool that ends after its step ended SHALL be logged and SHALL NOT fail a later step. An adapter SHALL
name the exit of its runtime only for an error of its connection.

#### Scenario: Pipeline: A late error of a tool does not fail the next step

- **WHEN** a tool of one step returns an error after the next step started
- **THEN** the next step takes no error

#### Scenario: Pipeline: A step's tools are called with the arguments journaled

- **WHEN** the model calls a tool with blank arguments on the native engine
- **THEN** the provider is called with the empty object the step's tool part holds

#### Scenario: Pipeline: A tool that fails in the core ends the step of a runtime at once

- **GIVEN** a kept runtime whose step calls a tool for which the provider returns the error `E`, and which then goes
  on until it is stopped
- **WHEN** the step runs with a time limit of a minute
- **THEN** the step returns `E` and not the timeout's error, and the runtime is stopped
