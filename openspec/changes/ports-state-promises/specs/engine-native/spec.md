## ADDED Requirements

### Requirement: The tool calls of a step reach the provider one at a time
The provider of a request, `engine.Request.Tools`, SHALL be given the tool calls of a step one after the other, in
the order the model made them, and never two at once: the agent names the approvals of a step by that order. The
port SHALL say so at `Request.Tools`, and the suite `enginetest.Contract` SHALL hold a case that fails an
implementation of the port whose calls overlap.

#### Scenario: Pipeline: A step's tool calls reach the provider one at a time
- **GIVEN** a step whose first model call calls `read_note` twice, and a provider whose call fails when it runs
  while another call of it does
- **WHEN** the step runs on each implementation of the engine port
- **THEN** the step does not fail, the provider is given two calls, and the reply holds the two calls, each followed
  by its response
