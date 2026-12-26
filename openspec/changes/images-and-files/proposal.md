# Proposal: images-and-files

## Why

Duq currently accepts only plain text and voice messages from its owner and replies only with text or synthesized voice. When the owner sends a photo, screenshot, PDF, code file, or document in Telegram, Duq rejects it with "Only text messages are supported." Likewise, Duq has no way to send generated files or images back to the owner.

## What Changes

- **Channel port & Telegram adapter**: Add `channel.Attachment`, `channel.Inbound.Attachments`, `channel.Inbound.AttachmentError`, and the optional `channel.MediaSender` interface (`SendPhoto`, `SendDocument`). Implement inbound photo and document download (bounded by `DUQ_MEDIA_MAX_BYTES`, default 10 MiB) and outbound `SendPhoto` / `SendDocument` in `internal/channel/telegram`.
- **Dialog & Journal**: Add `dialog.Blob` part type (`Name`, `MimeType`, `Data []byte`) following OpenTelemetry GenAI semantic conventions (`A-19`). Accept owner messages with attachments in `internal/agent/intake.go` (with or without caption) and persist them in `input.received` (`A-6`). Handle blob parts in context assembly, truncation (`within`), and journal `lookback`.
- **Engines & Remote gRPC**: Extend `proto/duq/engine/v2/engine.proto` `Part` with backward-compatible `mime_type` (field 7) and `data` (field 8), raise internal gRPC message size limits to 32 MiB, and support multimodal blob delivery across `native`, `claude`, `antigravity`, and `transcript`.
- **Outbound `send_file` tool**: Add a built-in, machine-free `send_file` tool (`Consequences: false`) wired per turn to `channel.MediaSender`, allowing Duq to send images (as photos or documents) and files (from UTF-8 text or base64 bytes) to the owner's active channel.
- **Configuration**: Declare `DUQ_MEDIA_MAX_BYTES=10485760` in `deploy/.env.example` and pass `${DUQ_MEDIA_MAX_BYTES:-10485760}` in `deploy/compose.yaml`.

## Capabilities

### New Capabilities

- `images-and-files`: Owner sends photos or files and asks about them; Duq receives and understands them across all engines and sends files and images back to the owner.

### Modified Capabilities

None.

## Impact

- `internal/dialog`, `internal/channel`, `internal/channel/channeltest`, `internal/channel/telegram`
- `internal/agent` (`intake.go`, `context.go`, `turns.go`, `lookback.go`, `media.go`, `system.md`)
- `proto/duq/engine/v2/engine.proto`, `internal/gen/duq/engine/v2`, `internal/engine/remote`
- `internal/engine/native`, `internal/engine/claude`, `internal/engine/antigravity`, `internal/engine/transcript`
- `cmd/duq` (`core.go`, `engine.go`, `outside.go`), `deploy/.env.example`, `deploy/compose.yaml`, `docs/capabilities.md`
