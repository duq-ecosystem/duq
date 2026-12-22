## REMOVED Requirements

### Requirement: The kinds of an input are one table of the agent
**Reason**: Its scenario `Pipeline: A long text with choices is cut as an answer is` required a text with choices to
be sent as several messages with the buttons under the last, which is the defect: a message with buttons is one
message. The scenario was no part of what the requirement states, and a requirement loses a scenario only whole.
**Migration**: `Every kind of an input is an entry of one table of the agent` holds the requirement's text and its
other scenarios unchanged; `A text with choices is one message` of `engine-command` holds what a text with choices
is sent as.

## ADDED Requirements

### Requirement: Every kind of an input is an entry of one table of the agent

The agent SHALL decide everything that differs between the kinds of an input from one table that holds one entry per
kind, and SHALL refuse an input of a kind the table does not hold.

#### Scenario: Pipeline: An input of an unknown kind is refused

- **WHEN** the journal holds an input of a kind the agent does not know
- **THEN** the agent's start returns an error that names the kind

#### Scenario: Pipeline: A turn that ends without a step is written in one append

- **WHEN** the owner presses a button of an approval that is no longer pending, on a turn not started
- **THEN** the journal receives `turn.started` and `turn.finished` in one append

#### Scenario: The owner approves, lets an approval lapse and chooses an engine as before

- **WHEN** the owner asks for a tool of a connected server and approves its card, asks again and sends a new message
  instead of pressing, and sends `/engine`
- **THEN** the tool's answer follows the approval, the unanswered card loses its buttons and the new message is
  answered, and the engines are offered as choice buttons
