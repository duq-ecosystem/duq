## MODIFIED Requirements

### Requirement: The native engine names the provider's refusals
A response of the provider with a status other than 200 SHALL fail the step. The status 401 SHALL be the signed-out
error; the status 402 SHALL be `the model provider's balance is used up.`; any other SHALL be
`the model provider answered <status>: <message>`, with the message of the provider's error, or, when the body holds
none, the text of the status, and nothing more.

#### Scenario: Used-up balance is named
- **GIVEN** a running core with the engine `native` whose provider answers 402
- **WHEN** the owner sends a message
- **THEN** the answer is `Turn failed: the model provider's balance is used up.`

#### Scenario: Provider error is shown with its message
- **GIVEN** a running core with the engine `native` whose provider answers with a status S other than 200, 401 and
  402 and an error with the message M
- **WHEN** the owner sends a message
- **THEN** the answer is `Turn failed: the model provider answered S: M`

#### Scenario: Pipeline: A provider's error without a message is told by its status
- **GIVEN** the `native` engine with a transport that answers 502 with the body `<html>Bad Gateway</html>`
- **WHEN** a step runs
- **THEN** its error is `the model provider answered 502: Bad Gateway`, on one line
