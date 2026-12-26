## 1. Ports and Protobuf

- [x] 1.1 Add `dialog.Blob` part type (`Name`, `MimeType`, `Data []byte`) and helpers (`HasBlobs`, `BlobSummary`, `IsImage`, `IsTextFile`) in `internal/dialog`.
- [x] 1.2 Add `channel.Attachment`, `channel.Inbound.Attachments`, `channel.Inbound.AttachmentError`, and `channel.MediaSender` (`SendPhoto`, `SendDocument`) in `internal/channel` and `internal/channel/channeltest`.
- [x] 1.3 Add `mime_type = 7` and `data = 8` to `Part` in `proto/duq/engine/v2/engine.proto`, regenerate `internal/gen/duq/engine/v2`, and update `internal/engine/remote/wire.go`.

## 2. Telegram Adapter and Configuration

- [x] 2.1 Add `DUQ_MEDIA_MAX_BYTES=10485760` to `deploy/.env.example`, `deploy/compose.yaml`, `internal/channel/telegram/adapter.go`, and `cmd/duq/core.go`.
- [x] 2.2 Implement inbound `m.Photo` and `m.Document` download in `internal/channel/telegram/receive.go` with `DUQ_MEDIA_MAX_BYTES` enforcement and non-fatal `AttachmentError`.
- [x] 2.3 Implement `SendPhoto` and `SendDocument` in `internal/channel/telegram/send.go` with `channel.ErrRefused` classification.
- [x] 2.4 Add unit tests in `internal/channel/telegram/media_test.go`.

## 3. Agent Core and Outbound `send_file` Tool

- [x] 3.1 Update `internal/agent/intake.go` to accept inbound attachments (with or without text) and handle `AttachmentError`.
- [x] 3.2 Update `internal/agent/context.go` (`messageSeen`, `within`, `cutParts`) and `internal/agent/lookback.go` (`inputSummary`, `cleanEventData`) for `dialog.Blob`.
- [x] 3.3 Implement `NewSendFile` built-in tool in `internal/agent/media.go`, wire `channel.MediaSender` in `internal/agent/turns.go` and `cmd/duq/core.go`, and update `internal/agent/system.md`.
- [x] 3.4 Add unit tests in `internal/agent/media_test.go`.

## 4. Engines and gRPC Bounds

- [x] 4.1 Update `internal/engine/transcript` to represent past blobs compactly in `<conversation_history>` and expose current-turn blobs for runtime adapters.
- [x] 4.2 Update `internal/engine/native` (`wire.go`, `native.go`) to encode multimodal content parts (`image_url`, `file`, inline text) and account for blob sizes in `text()`.
- [x] 4.3 Update `internal/engine/claude` (`process.go`, `claude.go`, `joining.go`) to send `image`/`document`/text blocks and accurately count replayed blocks.
- [x] 4.4 Update `internal/engine/antigravity` (`runtime.go`, `antigravity.go`) to send `acp.ImageBlock`/`acp.ResourceBlock`/`acp.TextBlock` for initial and joining messages.
- [x] 4.5 Raise internal gRPC max message size to 32 MiB in `cmd/duq/outside.go` and `cmd/duq/engine.go`.
- [x] 4.6 Add unit tests for `remote`, `native`, `claude`, `antigravity`, and `transcript`.

## 5. Verification, Deployment, and Archival

- [x] 5.1 Run `openspec validate --strict`, `buf lint`, `buf breaking`, `go vet`, `go test -race`, and `go test ./test/specs`.
- [x] 5.2 Update `docs/capabilities.md` status for `images-and-files`.
- [ ] 5.3 Open PR, confirm CI passes within 3 minutes, merge to `master`, deploy and verify on production, archive OpenSpec change, and close `DUQ-5`.
