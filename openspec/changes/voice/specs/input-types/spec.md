## ADDED Requirements

### Requirement: Journal input.received supports talk turns and modality metadata

`input.received` (`internal/agent/events.go`) SHALL support `kind: "talk"` (for committed fast-talker voice turns) and optional fields `modality` (`"text"` | `"voice"`) and `node` (`string`, `omitempty`), while `model.replied` SHALL support optional `level`, `modality`, and `interrupted` fields.

#### Scenario: Pipeline: Telegram voice note records modality=voice in input.received
- **GIVEN** an inbound voice message from the owner in Telegram transcribed to `"напомни завтра"`
- **WHEN** `intake.accept` appends `input.received`
- **THEN** the event JSON contains `"modality":"voice"` and `"message":{"role":"user","parts":[{"type":"text","content":"напомни завтра"}]}`
