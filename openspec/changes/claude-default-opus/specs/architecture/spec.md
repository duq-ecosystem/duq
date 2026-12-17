## ADDED Requirements

### Requirement: The default model of the engine claude is Opus
The table of models SHALL name `claude-opus-5-5` for the level `default` of the engine adapter `claude`.

#### Scenario: Claude engine calls Opus by default
- **GIVEN** a running core whose engine is `claude`
- **WHEN** the owner sends a message
- **THEN** the engine's call names the model `claude-opus-5-5`
