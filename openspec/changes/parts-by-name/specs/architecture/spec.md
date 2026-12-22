## MODIFIED Requirements

### Requirement: The application is built only from all its parts

The application SHALL refuse to be built when a part it needs is absent, when its default channel is not among its
channels, or when two of its channels or two of its commands have one name; the error SHALL name what is wrong. The
approval gate SHALL have no behaviour for an absent provider.

#### Scenario: Pipeline: The agent is not built without its gate

- **WHEN** the agent is built from parts without the approval gate
- **THEN** it is not built and the error names the gate

#### Scenario: Pipeline: Two commands of one name are refused

- **WHEN** the agent is built with two commands named `probe`
- **THEN** it is not built and the error names `probe`

#### Scenario: Pipeline: Two channels of one name are refused

- **WHEN** the agent is built with two channels named `example`
- **THEN** it is not built and the error is `agent: two channels named "example"`
