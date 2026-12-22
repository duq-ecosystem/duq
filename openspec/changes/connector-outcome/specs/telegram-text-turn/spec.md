## ADDED Requirements

### Requirement: Notify appends a notice to the journal
`Notify` SHALL append the text as an input of the kind `notice` (`input-types`) and return the journal's error;
before `Start`, `agent: not started`.

#### Scenario: Pipeline: A notice the journal refuses is the error of Notify
- **GIVEN** a started agent whose journal fails every append with `E`
- **WHEN** `Notify` is called with `hello`
- **THEN** it returns `E`, and the channel is sent nothing

## MODIFIED Requirements

### Requirement: The application is started, run and told by three methods
`Start` SHALL find the owner and read the journal; it fails with `no owner is
paired; run the install command on the server` or `the owner has no account in the default channel <name>`.
`Run` SHALL serve until its context ends and return the first error of its parts.
`Notify` SHALL tell the application a notice. The application SHALL offer no method that sends the owner a text
past the journal: `Tell` is removed.

#### Scenario: Pipeline: A core without an owner does not start
- **GIVEN** an identity without an owner
- **WHEN** `Start` is called
- **THEN** it fails with `no owner is paired; run the install command on the server`, and the journal holds nothing

#### Scenario: Pipeline: A text told before the start is refused
- **GIVEN** an agent built by `agent.New` whose `Start` was not called
- **WHEN** `Notify` is called with `hello`
- **THEN** it fails with `agent: not started`, the journal holds nothing, and the channel is sent nothing
