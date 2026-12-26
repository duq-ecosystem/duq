## ADDED Requirements

### Requirement: Multimodal text and binary media chat on paired nodes
`ClientService` SHALL serve `SendMessage` (text and binary `MessageAttachment` blobs bounded by `DUQ_MEDIA_MAX_BYTES` for authenticated paired nodes, delivering text turns without unprompted speaker TTS) and `GetTurnMedia` (raw turn media bytes), while `ListActivity` and `WatchActivity` emit `MediaRef` metadata only and `HudServer` proxies `POST /<token>/send` (`multipart/form-data`) and `GET /<token>/media` in binary Protobuf.

#### Scenario: Pipeline: Node HUD sends multimodal chat messages and serves turn media without WebSocket base64
- **GIVEN** a paired node HUD connected to `ClientService` with an active `node` channel
- **WHEN** the HUD posts a `multipart/form-data` message with text and binary image/video attachments to `/<token>/send`, receives `WatchActivity` updates, and fetches `/<token>/media`
- **THEN** `intake` records a `text`-modality `node` turn with `dialog.Blob` parts without triggering `Speech.Converse`, `WatchActivity` emits `MediaRef` metadata without raw bytes, and `/<token>/media` returns the exact binary attachment bytes and MIME type
