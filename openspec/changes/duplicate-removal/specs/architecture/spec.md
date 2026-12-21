## ADDED Requirements

### Requirement: The model's message and an approval's fields have one source

The message of the model that an engine adapter returns from a step SHALL be built by one function of the engine
port. The fields of an approval SHALL be declared by one type. A file Duq replaces SHALL be written by one function, which leaves the file whole or
untouched. A variable that must be above zero SHALL be marked so on the field that reads it, and refused by the
reader of the variables.

#### Scenario: Pipeline: The model's message is built by one function

- **WHEN** the function is given a thought, its reasoning and a text
- **THEN** it returns the assistant's message of a reasoning part and a text part, in that order
- **AND** without a thought it returns the text part alone, and without a text the reasoning part alone

#### Scenario: Pipeline: A requested approval keeps its keys in the journal

- **WHEN** a step requests an approval
- **THEN** the event `approval.requested` holds the keys `id`, `channel`, `address`, `tool`, `description` and
  `arguments`

#### Scenario: Pipeline: A replaced file is whole or untouched

- **WHEN** the function writes a content and a mode to a path that holds an older file
- **THEN** the path holds the content with the mode, and its directory holds no other file

#### Scenario: Pipeline: A variable that must be above zero is refused where it is read

- **WHEN** the variables are read into a struct whose field `DUQ_X` is marked as above zero, and `DUQ_X` is `0`
- **THEN** the reading fails with the text `DUQ_X: not above zero: 0`

#### Scenario: The owner talks to Duq and approves an action as before

- **WHEN** the owner asks for a tool of a connected server that asks, and approves its card
- **THEN** the card shows the tool, its description and its arguments, and the answer follows the approval
