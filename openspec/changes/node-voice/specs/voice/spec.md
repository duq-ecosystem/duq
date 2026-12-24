## ADDED Requirements

### Requirement: Single node binary handles Linux device voice without a separate daemon

`duq-node` SHALL be the sole binary and systemd service on Linux audio devices, carrying both `NodeService` and full-duplex `NodeVoiceService.Stream` over one gRPC connection.

#### Scenario: Pipeline: PipeWire target resolver rejects missing echo-cancel nodes
- **GIVEN** a host PipeWire node list without `echo-cancel-capture`/`echo-cancel-playback` or `echo-cancel-sink`
- **WHEN** `ResolveTargets` checks available nodes
- **THEN** it returns an error naming the missing PipeWire AEC nodes without opening raw ALSA
