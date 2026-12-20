## MODIFIED Requirements

### Requirement: A channel sends messages with choices

A channel with choice buttons SHALL deliver a text with its choices in the rows given, return the platform's
identifier of the message, and replace the text and the buttons of a message it sent. It SHALL hand a press to the
core with the choice's identifier, the message's identifier and the presser as its sender. Telegram SHALL carry the
identifier in the callback data as `ch:<identifier>` and SHALL treat the press as it treats a press on an approval
button.

#### Scenario: Pipeline: Telegram sends the choices as one row of inline buttons
- **WHEN** the text `Engine: native` is sent with one row of the choices `engine:claude` labelled `claude` and
  `engine:antigravity` labelled `antigravity`
- **THEN** one `sendMessage` carries the text and one row of two inline buttons with those labels and the callback
  data `ch:engine:claude` and `ch:engine:antigravity`

#### Scenario: Pipeline: Telegram hands a press on a choice to the core
- **WHEN** a callback query with the data `ch:engine:claude` arrives from a private chat
- **THEN** the core is handed an inbound with the choice `engine:claude`, the identifier of the pressed message and
  the presser as its sender
- **AND** the callback query is answered after the core accepted it

#### Scenario: Pipeline: Telegram sends each row as a row of the keyboard
- **WHEN** a text is sent with two rows of one choice each
- **THEN** the `sendMessage` carries a keyboard of two rows, and the identifier of the sent message is returned

#### Scenario: Pipeline: Telegram updates the buttons of a message
- **WHEN** the choices of a sent message are updated
- **THEN** one `editMessageText` carries the message's identifier, the text and the new keyboard
- **AND** Telegram's answer `message is not modified` counts as success
