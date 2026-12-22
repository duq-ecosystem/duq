## ADDED Requirements

### Requirement: The card of connectors_set_tools says what is set

The card of `connectors_set_tools` SHALL be the one line `Set <n> tools of <title> to <state>`, with `1 tool` for
one: the number of the tools the approval sets, the connector's title and the state of the call. Under it the
channel shows the frozen arguments, which name every one of those tools. The card SHALL hold nothing of the
description of `connectors_set_tools`, which is written for the model.

#### Scenario: The owner sees what is set, and no text written for the model
- **GIVEN** `context7` connected on production
- **WHEN** the owner tells Duq that one tool of Context7, named by its name, may run without asking
- **THEN** the card in Telegram shows `connectors_set_tools`, the line `Set 1 tool of Context7 to free` and the
  arguments with the name of that tool, and holds neither `Set how tools of a connected server run` nor
  `A key is never taken from the conversation`

#### Scenario: Pipeline: The card of setting tools is one line of Duq's
- **GIVEN** a connector `srv` titled `Title of srv` with the tools `a` and `b`
- **WHEN** the model calls `connectors_set_tools` for `srv` and `free` with no tools, and for `srv`, the tool `a`
  and `off`
- **THEN** the cards are `Set 2 tools of Title of srv to free` and `Set 1 tool of Title of srv to off`, and the
  frozen arguments name `a` and `b`, and `a`
