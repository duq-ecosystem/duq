## ADDED Requirements

### Requirement: The owner inspects voice health and paired nodes in the client

The core SHALL report live `duq-voice` gRPC health and paired node connection/voice capability status in `ClientService.GetStatus`, and the Mini App SHALL display both cleanly without cluttering the `Home` and `System` screens.

#### Scenario: Pipeline: GetStatus reports live voice health and paired nodes
- **GIVEN** `clientStatus` wired with a voice health check, `nodes.Store`, and live connected tunnels
- **WHEN** `Status` is called
- **THEN** `SystemStatus` includes real `VoiceHealthy` and sorted `Nodes` with `Connected` and `Voice` flags

#### Scenario: Mini App shows live voice health and node status without clutter
- **GIVEN** `GetStatus` returns `voiceHealthy: true` (or `false`) and paired nodes
- **WHEN** the owner views `Home` and `System` in the Mini App
- **THEN** `Home` shows `Voice & Nodes` with live health and concise node summary, and `System` shows live `Voice` health and the `Nodes` list
