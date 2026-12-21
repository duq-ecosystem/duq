## ADDED Requirements

### Requirement: What the adapters of a vendor's runtime share is written once

The step bounded by its timeout, the kept process started again when it is gone, the offer of a step's tools
through the bridge and the taking of its parts and its first error SHALL be written once, outside the adapters; an
adapter SHALL hold only what is its vendor's.

#### Scenario: Pipeline: A step past its timeout stops what it left running

- **GIVEN** a step that does not end, and a timeout
- **WHEN** the timeout passes on the fake clock
- **THEN** the step ends with the timeout's error, and what it left running is stopped

#### Scenario: Pipeline: A step whose caller is gone ends with the caller's error

- **GIVEN** a step that does not end
- **WHEN** the caller's context ends before the timeout
- **THEN** the step ends with the context's error, and what it left running is stopped

#### Scenario: The owner is answered on a subscription runtime as before

- **WHEN** the new version is deployed, the engine is switched to a subscription runtime, and the owner sends a
  message that needs a tool of Duq
- **THEN** the draft shows the thinking, the tool is offered and run through the approval as before, and the
  answer arrives
