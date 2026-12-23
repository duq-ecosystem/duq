## ADDED Requirements

### Requirement: A text no model wrote is shown as it is written

The reply of a command, with or without buttons, and the text `Turn failed: <cause>` SHALL be given to the channel as
`channel.Plain` returns them: the Markdown that shows a text as it is, each character that writes a mark escaped by a
backslash, `<` and `&` written as `&lt;` and `&amp;`, and the spaces a line begins with made spaces that do not
break. The draft of an answer SHALL escape the block being written by the same function.

#### Scenario: The owner reads the whole form of a key
- **GIVEN** the production installation
- **WHEN** the owner sends `/key`
- **THEN** the owner reads `/key <name> <key>` and `/key <name> <value> <key>` in the answer

#### Scenario: Pipeline: A text of Duq keeps its brackets, marks and indents
- **WHEN** `Plain` is given `/key srv <key>`, `  __init__: asks` and `plain words`
- **THEN** it returns `/key srv &lt;key\>`, two spaces that do not break and `\_\_init\_\_: asks`, and `plain words`

#### Scenario: Pipeline: The reply of a command is shown as it is written
- **GIVEN** a command that replies `Send /key srv <key>`, and one that replies `a_b` with a choice
- **WHEN** the owner calls each in a channel with choices
- **THEN** the channel is given `Send /key srv &lt;key\>`, and `a\_b` with the button
