## MODIFIED Requirements

### Requirement: The Antigravity engine sends the messages of a running step as later prompts
The adapter SHALL send each message of `Request.Joining` as one more `session/prompt`, one at a time, once the runtime works on the open prompt. The answer of a replaced prompt SHALL end nothing, whatever its stop reason or usage; that of the last prompt SHALL end the step. A later prompt that fails without replacing the open prompt SHALL NOT be counted, and no more SHALL be sent in the step. A runtime before 1.5.31, or naming no version, SHALL be sent none.

#### Scenario: Pipeline: A runtime that takes no later prompt is sent none
- **GIVEN** a runtime that names the version `1.5.30`
- **WHEN** a message arrives during a step
- **THEN** the runtime is sent one prompt, and `Joined` is 0

#### Scenario: Pipeline: A recorded prompt sent during a tool is answered once
- **GIVEN** the recording `joined-tool`, in which the runtime answers the first prompt at once when a second one comes during
  a tool, and the second when the work ends
- **WHEN** a step runs on it and is given the message
- **THEN** the reply is the one answer of the last prompt, and `Joined` is 1

#### Scenario: Pipeline: A recorded prompt sent during an answer continues it
- **GIVEN** the recording `joined-answer`, in which the first prompt is answered without usage and the model, its answer
  written, writes a second one that begins with two line breaks
- **WHEN** a step runs on it and is given the message
- **THEN** the reply holds both answers with one empty line between them and the usage of the last model call

#### Scenario: Pipeline: A recorded prompt the runtime refuses leaves the step to the first
- **GIVEN** the recording `joined-refused`, in which a prompt sent while a permission request is open fails with -32603
- **WHEN** a step runs on it and is given the message
- **THEN** the step is answered by the first prompt, and `Joined` is 0

#### Scenario: Pipeline: A later prompt refused after the open prompt answered leaves the step to the open one
- **GIVEN** a running prompt that completes its turn and returns its answer before a sent later prompt's refusal error arrives
- **WHEN** the step finishes with another message still waiting in `Request.Joining`
- **THEN** the step returns the completed open prompt's answer and usage with `Joined` equal to 0, and sends no third prompt
