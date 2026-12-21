## ADDED Requirements

### Requirement: The model's message and an approval's fields have one source

The message of the model that an engine adapter returns from a step SHALL be built by one function of the engine
port. The fields of an approval SHALL be declared by one type.

#### Scenario: Pipeline: The model's message is built by one function

- **WHEN** the function is given a thought, its reasoning and a text
- **THEN** it returns the assistant's message of a reasoning part and a text part, in that order
- **AND** without a thought it returns the text part alone, and without a text the reasoning part alone

#### Scenario: Pipeline: A requested approval keeps its keys in the journal

- **WHEN** a step requests an approval
- **THEN** the event `approval.requested` holds the keys `id`, `channel`, `address`, `tool`, `description` and
  `arguments`

#### Scenario: The owner talks to Duq and approves an action as before

- **WHEN** the owner asks for a tool of a connected server that asks, and approves its card
- **THEN** the card shows the tool, its description and its arguments, and the answer follows the approval
