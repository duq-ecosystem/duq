## ADDED Requirements

### Requirement: Every engine keeps one contract of a reply and of its errors

The reply of every engine adapter SHALL hold its parts in the order the engine port states: the reasoning when the
model thought, the tool parts of the step, the text. The engine reached over gRPC SHALL return every error the engine
port names as that error.

#### Scenario: Pipeline: A reply has its parts in the port's order

- **WHEN** a step of an engine adapter ends with reasoning, tool calls and a text
- **THEN** its message holds the reasoning part, then the tool parts, then the text part

#### Scenario: Pipeline: Every error of the port crosses the engine service

- **WHEN** the served engine fails a call with an error the engine port names
- **THEN** the client of the engine port returns an error that is that error

#### Scenario: Pipeline: A tool call with no tool offered ends the call

- **WHEN** the engine service sends a tool call in a call that offered no tool
- **THEN** the call ends with an error that names the tool

### Requirement: The engine port holds no logic of its adapters

The engine port package SHALL hold interfaces, values and their constructors. What the adapters share to start a
runtime and to bound a step SHALL be in a package only the adapters import. An engine adapter SHALL read nothing of
the machine's environment past its configuration.

#### Scenario: Pipeline: The shared code of the adapters is imported by the adapters only

- **WHEN** the linter runs
- **THEN** it refuses an import of `internal/engine/process` anywhere but `internal/engine/native`,
  `internal/engine/claude` and `internal/engine/antigravity`

#### Scenario: The owner talks to Duq on the engine of a vendor's CLI as before

- **WHEN** the owner asks for a tool of a connected server, approves its card, and then sends `/engine`
- **THEN** the tool's answer follows the approval, and the engines are offered as choices
