## ADDED Requirements

### Requirement: A tool call of the provider's stream is named by an index the message holds or the next

A piece of a tool call in the provider's stream SHALL name, by its `index`, a call the message already holds, to
which it is added, or the next free one, which begins a call. Any other index SHALL fail the step with
`the model provider sent tool call index <index> after <calls> calls`, and nothing SHALL be allocated for it.

#### Scenario: Two tools of one answer run on the native engine

- **GIVEN** the production installation with the engine `native`
- **WHEN** the owner sends one message that needs two tools of Duq in one answer of the model
- **THEN** both tools are run, and the answer arrives

#### Scenario: Pipeline: A tool call index past the next free one fails the step

- **GIVEN** the `native` engine whose provider streams one chunk with a tool call of the index 2 and no call before
- **WHEN** a step runs
- **THEN** its error is `the model provider sent tool call index 2 after 0 calls`, and no tool is called

#### Scenario: Pipeline: A negative tool call index fails the step

- **GIVEN** the `native` engine whose provider streams a tool call of the index -1
- **WHEN** a step runs
- **THEN** its error is `the model provider sent tool call index -1 after 0 calls`, and no tool is called

#### Scenario: Pipeline: The pieces of two tool calls that interleave make two calls

- **GIVEN** the `native` engine whose provider streams the calls of the indexes 0 and 1 in one chunk, and then a
  piece of the arguments of the index 0
- **WHEN** a step runs
- **THEN** the two tools are called in the order of their indexes, the first with its arguments whole
