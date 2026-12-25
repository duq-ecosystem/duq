## ADDED Requirements

### Requirement: Client nodes exclude server host operations
`duq` SHALL serve `NodeService`, `NodeVoiceService`, and `NodeUpdateService` on `DUQ_NODES_ADDR` (`:9090`, TLS 1.3 with SPKI pinning) exclusively for paired client devices, without `SwitchEngine` or `local` server-node flags.

#### Scenario: Client nodes no longer carry SwitchEngine or local server flag
- **WHEN** client nodes connect to `:9090` or are listed via `nodes.Manager`
- **THEN** they represent paired client devices only
- **AND** server-side engine switching is handled by `nest`
