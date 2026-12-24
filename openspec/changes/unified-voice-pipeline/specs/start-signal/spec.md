## MODIFIED Requirements

### Requirement: The model sees the command's mark
The model SHALL see the message of a `kindMessage` input preceded by its channel source line (`[channel: <channel>, modality: text]`) and, when `command` is non-empty, `[command /<name>]` before the message text.

#### Scenario: The model sees the mark
- **WHEN** the core makes the model call of the turn of the owner's `/help` on `telegram`
- **THEN** the message of that input in the call is `[channel: telegram, modality: text]\n[command /help]\n/help`
