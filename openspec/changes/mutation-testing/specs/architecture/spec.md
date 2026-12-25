## MODIFIED Requirements

### Requirement: What the adapters of a vendor's runtime share is written once

The step bounded by its timeout, the kept process started again when it is gone, the offer of a step's tools
through the bridge, the taking of its parts, the end of a step at an error of its tools and the stop of the runtime
of a step that failed SHALL be written once, outside the adapters; an adapter SHALL hold only what is its vendor's,
and SHALL stop its runtime for no failure of its own.

#### Scenario: Pipeline: A step past its timeout stops what it left running

- **GIVEN** a step that does not end, and a timeout
- **WHEN** the timeout passes on the fake clock
- **THEN** the step ends with the timeout's error, and what it left running is stopped

#### Scenario: Pipeline: A step whose caller is gone ends with the caller's error

- **GIVEN** a step that does not end
- **WHEN** the caller's context ends before the timeout
- **THEN** the step ends with the context's error, and what it left running is stopped

#### Scenario: Pipeline: A step that answers after its context ended still stops and fails

- **GIVEN** a step whose function returns no error after its bounded context has already ended
- **WHEN** `step.Timed` finishes
- **THEN** it returns the ended context's error joined with the error of `stop`, and calls `stop`

#### Scenario: Pipeline: A step that fails within its time stops what it left running

- **GIVEN** a step that returns the error `E` before its timeout, and a stop that returns the error `S`
- **WHEN** the step is run within the timeout
- **THEN** it ends with `E` joined with `S` and not with the timeout's error, and the stop was called

#### Scenario: The owner is answered on a subscription runtime as before

- **WHEN** the new version is deployed, the engine is switched to a subscription runtime, and the owner sends a
  message that needs a tool of Duq
- **THEN** the draft shows the thinking, the tool is offered and run through the approval as before, and the
  answer arrives
