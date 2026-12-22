## ADDED Requirements

### Requirement: The native engine tells the model that a tool's response is an error

The `native` adapter SHALL build the provider's message of a tool's response in one function, for the call that
follows the tool and for the history replayed in a later turn alike: the role `tool`, the identifier of the call and
the content. The content of a response that is an error SHALL be the line `[tool error]`, a line break and the
content of the response; the content of any other response SHALL be the content of the response alone.

#### Scenario: Pipeline: A tool's error is marked in the call that follows the tool

- **GIVEN** the `native` engine whose model calls `read_note`, and a tool `read_note` whose result is the error
  `no such note`
- **WHEN** a step runs
- **THEN** the second request ends with the tool message whose content is `[tool error]`, a line break and
  `no such note`

#### Scenario: Pipeline: A tool's error is marked the same way in the replayed history

- **GIVEN** a request whose history holds a tool response `missing` that is an error and a tool response `alpha`
  that is none
- **WHEN** a step of the `native` engine runs
- **THEN** the request carries the tool message `[tool error]`, a line break and `missing`, and the tool message
  `alpha`

#### Scenario: Pipeline: Arguments that are not JSON are answered as an error

- **GIVEN** the `native` engine whose model calls `read_note` with the arguments `{"path":`
- **WHEN** a step runs
- **THEN** the second request carries the tool message `[tool error]`, a line break and
  `invalid arguments for tool "read_note": not JSON`
