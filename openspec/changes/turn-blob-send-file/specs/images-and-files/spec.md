## ADDED Requirements

### Requirement: Zero-base64 turn blob delivery via send_file
On `channel.MediaSender` turns, `agent` SHALL record non-empty `tools.Result.Blobs` per turn as `blob_1`, `blob_2`, ... (and `"latest"`), appending `[blob_id=blob_<n> mime=<mime> bytes=<len>]` to `Result.Content`. `send_file` SHALL accept `blob_id` (mutually exclusive with `content` and `data_base64`), default `mime_type` from `blob.MimeType`, and send raw bytes within `DUQ_MEDIA_SEND_MAX_BYTES`.

#### Scenario: Pipeline: send_file delivers turn tool blobs without base64
- **WHEN** tool calls in a `channel.MediaSender` turn return `tools.Result.Blobs` and the model invokes `send_file` with `blob_id` (`"blob_1"`, `"latest"`, unknown IDs, or conflicting payload fields)
- **THEN** `agent` appends `[blob_id=blob_<n> mime=<mime> bytes=<len>]` to each tool result, delivers matching blobs via `SendPhoto` or `SendDocument` using `blob.MimeType` when `mime_type` is omitted, isolates blobs across turns, and rejects unknown IDs, empty turn blobs, oversized payloads, or multiple payload sources
