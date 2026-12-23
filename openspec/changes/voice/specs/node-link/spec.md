## ADDED Requirements

### Requirement: Node connections use ECDSA P-256 TLS with SPKI pinning and persist node capabilities

`DUQ_NODES_PORT` (`9090`) SHALL serve gRPC over TLS using an ECDSA P-256 certificate stored under `secrets.NodesTLS()` (`tls/nodes`). `duq-node` SHALL pin the core's certificate SPKI SHA-256 digest via `DUQ_NODE_TLS_PIN` (with no system-CA fallback). Upon accepting a node tunnel, `link.Link` SHALL persist `version`, `audio_in`, `audio_out`, `wake_word`, and `last_seen_at` into Postgres table `nodes` (`0011_voice.sql`).

#### Scenario: Pipeline: Node rejects mismatched SPKI pin
- **GIVEN** a core serving TLS on `bufconn`/loopback with cert A and `duq-node` configured with `DUQ_NODE_TLS_PIN` of cert B
- **WHEN** `duq-node` dials the core
- **THEN** the TLS handshake fails before any metadata or node key is sent

### Requirement: Authenticated node audio streams proxy transparently to P-7

`P-1` SHALL serve `duq.node.v1.NodeVoiceService/Stream(stream AudioUp) returns (stream AudioDown)` on `DUQ_NODES_PORT`. After authenticating `duq-node-name` and `authorization: Bearer <node_key>`, `P-1` SHALL overwrite `AudioUp.node` with the authenticated node name and proxy frames directly to `P-7` (`VoiceService.Stream`) without decoding Opus frames.

#### Scenario: Pipeline: NodeVoiceService overwrites spoofed node name before forwarding to P-7
- **GIVEN** an authenticated node `"kitchen"` sending `AudioUp{node: "spoofed"}`
- **WHEN** `NodeVoiceService.Stream` forwards the frame to `VoiceService.Stream`
- **THEN** `P-7` receives `AudioUp{node: "kitchen"}`
