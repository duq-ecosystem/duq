## MODIFIED Requirements

### Requirement: Status lists each voice-capable paired node as its own channel

`ClientService.GetStatus` SHALL include `NodeStatus.title` and replace the internal `"node"` multiplexer channel entry with each voice-capable paired node's display `title` (falling back to `name` when `title` is empty), omitting headless non-voice nodes from `Channels`. The Mini App SHALL display each node's `title` (falling back to `name`) on `Home`, `Nodes`, and `Channels`.

#### Scenario: Pipeline: GetStatus expands voice nodes as node/<name> channels
- **GIVEN** `clientStatus` with `"telegram"` and `"node"` in `channels`, paired `kitchen` (`Title="", AudioIn=true, AudioOut=true`) and `server` (`AudioIn=false, AudioOut=false`)
- **WHEN** `Status` is called
- **THEN** `SystemStatus.Channels` contains `"telegram"` and `"kitchen"` (no `"node"` multiplexer entry or headless `server`)

#### Scenario: Pipeline: GetStatus expands voice nodes by user title or name
- **GIVEN** `clientStatus` with `"telegram"` and `"node"` in `channels`, paired `living-pc` (`Title="ПК в гостиной", AudioIn=true, AudioOut=true`), `kitchen` (`Title="", AudioIn=true, AudioOut=true`), and `server` (`AudioIn=false, AudioOut=false`)
- **WHEN** `Status` is called
- **THEN** `SystemStatus.Channels` is `["telegram", "ПК в гостиной", "kitchen"]` and each `NodeStatus` carries its `Title`
