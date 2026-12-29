# persona Specification

## MODIFIED Requirements

### Requirement: Boot-sealed multi-contour persona compilation with byte budgets
`internal/persona` SHALL compile Duq's system instructions once from `Capabilities` (`Channels`, `Speech`, `Nodes`, `Client`, `Media`, `Rich`) and `Marks` into immutable `Compiled.Agent` (`<= 3600` UTF-8 bytes) for `Default` turns and compaction and `Compiled.Talker` (`<= 1200` UTF-8 bytes) for `CheapEngine` voice, omitting instructions for unwired capabilities.

#### Scenario: Pipeline: Persona compiler produces deterministic bounded Agent and Talker contours
- **GIVEN** `persona.Capabilities` with `Channels: []string{"telegram"}`, `Speech: true`, `Nodes: true`, `Client: true`, `Media: true`, and `Rich: true`
- **WHEN** `persona.Compile` is called twice with the agent's `Marks`
- **THEN** both calls return identical `Compiled.Agent` and `Compiled.Talker` strings, `len(Compiled.Agent)` is positive and at most `3600`, `len(Compiled.Talker)` is positive and at most `1200`, and `len(Compiled.Talker)` is strictly smaller than `len(Compiled.Agent)`

#### Scenario: Pipeline: Unwired capabilities emit zero dead instructions in compiled persona
- **GIVEN** `persona.Capabilities` with `Channels: []string{"telegram"}` and `Speech: false`, `Nodes: false`, `Client: false`, `Media: false`, `Rich: false`
- **WHEN** `persona.Compile` builds `Compiled.Agent`
- **THEN** `Compiled.Agent` names `telegram` and omits `set_reply`, `reply_modes`, `node/`, Mini App client, `send_file`, and `chat_action` instructions
