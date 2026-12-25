## ADDED Requirements

### Requirement: Status lists each voice-capable paired node as its own channel

`ClientService.GetStatus` SHALL replace the internal `"node"` multiplexer channel entry with `"node/<name>"` for each paired node that supports audio (`Voice == true`), omitting headless non-voice nodes from `Channels`.

#### Scenario: Pipeline: GetStatus expands voice nodes as node/<name> channels
- **GIVEN** `clientStatus` with `"telegram"` and `"node"` in `channels`, paired `laptop` (`AudioIn=true, AudioOut=true`) and `server` (`AudioIn=false, AudioOut=false`)
- **WHEN** `Status` is called
- **THEN** `SystemStatus.Channels` is `["telegram", "node/laptop"]`
