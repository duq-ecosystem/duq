## MODIFIED Requirements

### Requirement: The model gets the context from the journal
For every model call the core SHALL give the engine the system text of Duq, the latest summary when there is one,
and the messages of the turns the summary does not reach, in journal order. It SHALL name the engine session of the
latest `model.replied` after the latest `context.compacted`, when there is one. The runtime SHALL get Duq's system
text in place of its own and none of its built-in tools.

#### Scenario: Model is told the system text
- **WHEN** the owner sends `!system`
- **THEN** the answer is `echo: ` followed by the system text of Duq

#### Scenario: Model is offered no tools
- **WHEN** the owner sends `!tools`
- **THEN** the answer is `echo: none`

## ADDED Requirements

### Requirement: Every engine adapter gives the runtime the summary
The engine conformance suite SHALL also consist of the scenarios of this requirement. An adapter SHALL give the
runtime the summary of a call as the part of the conversation that precedes its messages, and SHALL report the token
counts the runtime reported.

#### Scenario: Engine gives the runtime the summary
- **WHEN** a call with the summary `earlier: tea`, the message `u:!summary` and no session runs
- **THEN** it returns the text `echo: earlier: tea`

#### Scenario: Engine gives the runtime the summary before the messages
- **WHEN** a call with the summary `earlier: tea`, the messages `u:one`, `a:echo: one`, `u:!history` and no session
  runs
- **THEN** it returns the text `echo: one`

#### Scenario: Engine without a summary gives none
- **WHEN** a call with the message `u:!summary` and no session runs
- **THEN** it returns the text `echo: none`

#### Scenario: Engine reports the usage of the runtime
- **WHEN** a call with the message `u:!usage 2000` runs
- **THEN** it returns the usage of 2000 input tokens and 10 output tokens
