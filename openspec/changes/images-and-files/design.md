# Design: images-and-files

## Context

Duq already supports inbound voice notes (`channel.Inbound.Voice`) and outbound voice replies (`channel.VoiceSender` + `speech.WithAudioSender` context callback + built-in speech tools). `images-and-files` follows the exact same port, journal, and tool patterns while keeping `internal/agent` and all ports machine-free (`A-3`).

## Goals / Non-Goals

**Goals:**
- Inbound photos and files from Telegram (and any future channel) with or without captions, bounded by `DUQ_MEDIA_MAX_BYTES` (default 10 MiB).
- Single-source-of-truth persistence in Postgres `events` (`A-6`) using `dialog.Blob` parts (`A-19`).
- Native multimodal input across all three engines (`native`, `claude`, `antigravity`) and over `EngineService` gRPC (`remote`).
- Outbound photos and files via `channel.MediaSender` and a built-in, machine-free `send_file` tool.

**Non-Goals:**
- Media albums (grouping multiple Telegram `media_group_id` updates into one delayed turn — each message already joins an in-flight turn via `message-joins-turn`).
- Video/sticker/location handling.
- External object storage (all conversation state stays in Postgres `A-6`).

## Decisions

1. **No new third-party dependencies**: `github.com/mymmrac/telego` already provides `GetFile`, `SendPhoto`, and `SendDocument`; `github.com/coder/acp-go-sdk` already provides `acp.ImageBlock` and `acp.ResourceBlock`; Go stdlib provides `mime`, `net/http.DetectContentType`, `encoding/base64`, and `unicode/utf8`.
2. **Oversized inbound attachments do not crash `Receive`**: Unlike transient network errors, an oversized file sent by the owner is a permanent user-level condition. `telegram.Receive` records `Inbound.AttachmentError` and hands the message to `intake`, which replies politely to the owner and advances the Telegram update offset.
3. **Text files inline, images/PDFs native**:
   - Images (`image/jpeg`, `image/png`, `image/gif`, `image/webp`) are sent natively to every engine (`image_url` data URI in `native`, base64 `image` block in `claude`, `acp.ImageBlock` in `antigravity`).
   - PDFs (`application/pdf`) are sent natively (`file` data URI in `native`, base64 `document` block in `claude`, `acp.ResourceBlock` with `BlobResourceContents` in `antigravity`).
   - UTF-8 text files (`text/*`, `application/json`, `application/xml`, `application/javascript`, `application/x-yaml`, `application/yaml`, `application/toml`, `application/x-sh`, or valid UTF-8 with no NUL bytes when MIME is `application/octet-stream` and under 512 KiB) are formatted as clearly framed inline text so every model can read code, logs, CSVs, and configs reliably.
   - Other binary files are passed as a safe metadata placeholder (`[attached file: <name> (<mime>, <N> bytes)]`) so providers never reject the whole turn with HTTP 400.
4. **Built-in `send_file` tool in `internal/agent`**:
   - Accepts `filename` (required), `content` (UTF-8 string) or `data_base64` (base64 string), optional `mime_type`, `caption`, and `as_document` (bool).
   - Uses a per-turn context callback (`WithMediaSender`) attached in `turns.go` when the active channel implements `channel.MediaSender`.
   - Routes `image/jpeg`, `image/png`, `image/webp` with `!as_document` to `SendPhoto`; everything else to `SendDocument`.
   - Enforces `DUQ_MEDIA_MAX_BYTES` on decoded payload size.
   - Purely machine-free (`A-3`): no filesystem or network imports.
5. **Internal gRPC message size**: Raise gRPC max send/recv message size between `P-1` and `P-5` in `cmd/duq/outside.go` (`dialService`) and `cmd/duq/engine.go` (`serveUntil`) to 32 MiB so 10 MiB attachments (plus JSON/base64 overhead) transfer reliably.
6. **Claude `joining` block accounting**: Track sent content block counts per joining message so multi-block messages (`text` + `image`) do not skew `joining.taken(n)` counts on `isReplay`.
