## ADDED Requirements

### Requirement: An open turn of a channel the core does not run stops the start
`Start` SHALL fail with `turn <origin> names the channel "<name>", which the core does not run` when the journal
holds an open turn whose input names a channel that is not among the channels of the core. The core SHALL call no
model and send nothing for any turn before it. The check SHALL be made once, at the start: an input received
later names a channel of this core.

#### Scenario: Pipeline: An open turn of a channel the core does not run stops the start
- **GIVEN** a journal that holds an `input.received` of the kind `message` with the origin `gone:one` and the
  channel `gone`, and nothing after it
- **WHEN** an agent whose one channel is `example` is started on it
- **THEN** `Start` returns `turn gone:one names the channel "gone", which the core does not run`, and the engine
  is not called
