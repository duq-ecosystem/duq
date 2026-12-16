## ADDED Requirements

### Requirement: Every engine adapter bounds a call and names its failures
The engine conformance suite SHALL also consist of the scenarios of this requirement. A call that takes longer than
the time limit of the engine's configuration SHALL fail with `the model did not answer in time.` An answer the model
did not finish SHALL fail with `the model's answer was cut off at its length limit.`, a refusal with
`the model refused to answer.`, and an answer without text with `the engine returned no text.`

#### Scenario: Engine ends a call at the time limit
- **GIVEN** an engine with the time limit of one second
- **WHEN** a call with the message `u:!hold gate` runs and the gate is never opened
- **THEN** it returns an error whose text is `the model did not answer in time.`
- **AND** a following call with the message `u:hello` returns the text `echo: hello`

#### Scenario: Engine reports an answer that was cut off
- **WHEN** a call with the message `u:!cut` runs
- **THEN** it returns an error whose text is `the model's answer was cut off at its length limit.`

#### Scenario: Engine reports a refusal
- **WHEN** a call with the message `u:!refuse` runs
- **THEN** it returns an error whose text is `the model refused to answer.`

#### Scenario: Engine reports an answer without text
- **WHEN** a call with the message `u:!silent` runs
- **THEN** it returns an error whose text is `the engine returned no text.`

#### Scenario: Engine takes user messages in a row
- **WHEN** a call with the messages `u:one`, `u:!history` and no session runs
- **THEN** it returns the text `echo: one`

## MODIFIED Requirements

### Requirement: Every engine adapter passes one conformance suite
The engine conformance suite SHALL consist of the scenarios of this requirement, written against the engine
interface only, and SHALL run each of them once per registered adapter, each adapter against the double of its
runtime or of its provider. No test names an adapter. An adapter without sessions returns an empty session.

#### Scenario: Engine answers from a context
- **WHEN** a call with the message `u:hello` and no session runs
- **THEN** it returns a model message with the reasoning part `thinking: hello` and the text part `echo: hello`, and
  the usage of 100 input tokens and 10 output tokens

#### Scenario: Engine continues its session
- **GIVEN** a call with the message `u:one` has returned the session S
- **WHEN** a call with the messages `u:one`, `a:echo: one`, `u:!history` and the session S runs
- **THEN** it returns the text `echo: one` and the session S

#### Scenario: Engine builds a session from a context
- **WHEN** a call with the messages `u:one`, `a:echo: one`, `u:two`, `a:echo: two`, `u:!history` and no session runs
- **THEN** it returns the text `echo: one|two`

#### Scenario: Engine rebuilds a lost session
- **WHEN** a call with the messages `u:one`, `a:echo: one`, `u:!history` and a session the runtime does not know runs
- **THEN** it returns the text `echo: one` and a session other than the one it was given

#### Scenario: Engine resumes a session in a new process
- **GIVEN** a call with the message `u:one` has returned the session S and the engine has been closed
- **WHEN** a new engine runs a call with the messages `u:one`, `a:echo: one`, `u:!history` and the session S
- **THEN** it returns the text `echo: one` and the session S

#### Scenario: Engine gives the runtime the system text
- **WHEN** a call with the system text `be brief` and the message `u:!system` runs
- **THEN** it returns the text `echo: be brief`

#### Scenario: Engine gives the runtime no tools
- **WHEN** a call with the message `u:!tools` runs
- **THEN** it returns the text `echo: none`

#### Scenario: Engine rejects a permission request
- **WHEN** a call with the message `u:!act` runs
- **THEN** it returns an error whose text is `the model tried to use a tool; tools are not available yet.`
- **AND** a following call with the message `u:hello` returns the text `echo: hello`

#### Scenario: Engine reports a runtime failure
- **WHEN** a call with the message `u:!fail` runs
- **THEN** it returns an error
- **AND** a following call with the message `u:hello` returns the text `echo: hello`

#### Scenario: Engine reports a runtime that exits
- **WHEN** a call with the message `u:!exit` runs
- **THEN** it returns an error
- **AND** a following call with the message `u:hello` returns the text `echo: hello`

#### Scenario: Pipeline: engine conformance suite runs for every adapter
- **WHEN** the pipeline runs the tests
- **THEN** its log shows every scenario of this requirement once per registered adapter, all passed
