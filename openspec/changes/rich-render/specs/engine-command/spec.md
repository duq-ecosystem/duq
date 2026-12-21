## MODIFIED Requirements

### Requirement: A channel sends messages with choices

A channel with choice buttons SHALL deliver a text with one button per choice and SHALL hand a press on one to the
core with the choice's identifier and the presser as its sender. Telegram SHALL carry the identifier in the callback
data as `ch:<identifier>` and SHALL treat the press as it treats a press on an approval button.

#### Scenario: Pipeline: Telegram sends the choices as one row of inline buttons
- **WHEN** the text `Engine: native` is sent with the choices `engine:claude` labelled `claude` and
  `engine:antigravity` labelled `antigravity`
- **THEN** one `sendRichMessage` carries the text and one row of two inline buttons with those labels and the callback
  data `ch:engine:claude` and `ch:engine:antigravity`

#### Scenario: Pipeline: Telegram hands a press on a choice to the core
- **WHEN** a callback query with the data `ch:engine:claude` arrives from a private chat
- **THEN** the core is handed an inbound with the choice `engine:claude` and the presser as its sender
- **AND** the callback query is answered after the core accepted it
