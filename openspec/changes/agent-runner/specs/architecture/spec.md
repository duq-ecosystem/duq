## ADDED Requirements

### Requirement: The application is tested through what it offers and stops in one place

The tests of the application SHALL enter it through its constructor, its start, its run, its telling and the
channel's receiving, on the in-memory implementations of its ports. The end of the core's context SHALL be told
apart from a failure in the runner alone.

#### Scenario: Pipeline: A message handed to the channel is answered by the running agent

- **GIVEN** the agent running on the in-memory channel, engine and journal
- **WHEN** the channel receives a message of the owner
- **THEN** the channel is sent the engine's answer, and the journal holds the turn

#### Scenario: Pipeline: A core that is stopped during a turn records no failure

- **GIVEN** the agent running a turn whose engine waits
- **WHEN** the context of the run ends
- **THEN** the run returns no error, and the journal holds no finished turn with an error

#### Scenario: The owner talks, approves and commands as before

- **WHEN** the new version is deployed, and the owner sends a message, approves a tool with consequences, rejects
  another, and sends `/engine`
- **THEN** each is answered as before the change
