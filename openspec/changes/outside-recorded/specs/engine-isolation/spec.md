## ADDED Requirements

### Requirement: A usage update of the Antigravity runtime that names no counts fails the step
A usage update of the running prompt that holds `_meta.antigravity` SHALL hold `turnUsage` under it, as every
recorded one does. One without `turnUsage` SHALL fail the step with `the Antigravity CLI reported a usage update
without its turn usage.`, and one whose value cannot be read with the error of reading it; neither is counted as a
usage of zero. A usage update without `_meta.antigravity` is dropped, as before.

#### Scenario: Pipeline: A usage update of the Antigravity runtime without its turn usage fails the step
- **GIVEN** a runtime that sends, during a prompt, a usage update whose `_meta.antigravity` is `{}`, and answers the
  prompt `end_turn` with a usage
- **WHEN** a step runs
- **THEN** the step fails with `the Antigravity CLI reported a usage update without its turn usage.`

#### Scenario: A turn on the Antigravity engine is answered with its usage as before
- **GIVEN** the production installation on `antigravity`
- **WHEN** the owner asks Duq to list the connected servers
- **THEN** the owner is answered with the list, and the journal's `model.replied` of the turn holds `input_tokens`
  and `cache_read_input_tokens` above zero
