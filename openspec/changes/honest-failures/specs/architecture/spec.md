## MODIFIED Requirements

### Requirement: Every engine adapter bounds a call and names its failures
A call that takes longer than the time limit of the engine's configuration SHALL fail with
`the model did not answer in time.` An answer the model did not finish SHALL fail with
`the model's answer was cut off at its length limit.`, a refusal with `the model refused to answer.`, an answer
without text with `the engine returned no text.`, and an answer for which the runtime reports no token counts with
`the engine reported no usage.`

#### Scenario: Engine ends a call at the time limit
- **GIVEN** an engine with a time limit
- **WHEN** a call takes longer than that limit
- **THEN** it returns an error whose text is `the model did not answer in time.`
- **AND** a following call is answered

#### Scenario: Engine reports an answer that was cut off
- **WHEN** the model's answer to a call ends at its length limit
- **THEN** the call returns an error whose text is `the model's answer was cut off at its length limit.`

#### Scenario: Engine reports a refusal
- **WHEN** the model refuses to answer a call
- **THEN** the call returns an error whose text is `the model refused to answer.`

#### Scenario: Engine reports an answer without text
- **WHEN** the model's answer to a call holds no text
- **THEN** the call returns an error whose text is `the engine returned no text.`

#### Scenario: Engine reports an answer without usage
- **WHEN** the runtime's answer to a call has text and reports no token counts
- **THEN** the call returns an error whose text is `the engine reported no usage.`

#### Scenario: Engine takes user messages in a row
- **WHEN** a call with the user messages `My word is tea.` and `What is my word?` in a row and no session runs
- **THEN** its text contains `tea`
