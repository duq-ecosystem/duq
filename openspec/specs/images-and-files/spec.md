# images-and-files Specification

## Purpose

Allows Duq's owner to send photos and files (with or without captions) and ask about them across all engine adapters, and allows Duq to send files and images back to the owner's active chat via `send_file`.

## Requirements

### Requirement: Inbound photos and files
`channel.Inbound` SHALL carry inbound photos, files, and static sticker/animation frames as `Attachments []channel.Attachment` (`Name`, `MimeType`, `Data`) plus `AttachmentError` on size refusals. `telegram.Receive` SHALL download private `m.Photo`, `m.Document`, `m.Sticker` (or its static `Thumbnail`), and `m.Animation` (or its `Thumbnail`) bounded by `DUQ_MEDIA_MAX_BYTES` without stopping polling on oversized files.

#### Scenario: Pipeline: Telegram receives photo and document
- **WHEN** the owner sends a photo or a document in a private Telegram chat within `DUQ_MEDIA_MAX_BYTES`
- **THEN** `telegram.Receive` downloads the file via `getFile` and hands `channel.Inbound` with `Attachments` populated and any caption in `Text`

#### Scenario: Pipeline: Telegram rejects oversized attachment without stopping receive
- **WHEN** the owner sends a photo or document whose size exceeds `DUQ_MEDIA_MAX_BYTES`
- **THEN** `telegram.Receive` sets `Inbound.AttachmentError` without downloading the file and continues polling

### Requirement: Multimodal dialog parts and journal persistence
`dialog.Part` SHALL support `dialog.Blob` (`type: "blob"`) with `Name`, `MimeType`, and `Data []byte`. `agent` intake SHALL accept owner messages with attachments (with or without text), record them as `dialog.Blob` parts in `input.received`, preserve them in turn context, omit large blob payloads during context truncation (`within`), and summarize them concisely in `journal` lookback.

#### Scenario: Pipeline: Agent accepts photo or file without text
- **WHEN** the owner sends a message with an attachment and empty text
- **THEN** `agent` records the message with its `dialog.Blob` part in the journal and passes it to the engine instead of replying with the text-only message

#### Scenario: Pipeline: Agent reports oversized attachment error
- **WHEN** an inbound message carries `AttachmentError`
- **THEN** `agent` replies to the owner explaining that the attachment could not be accepted without recording a broken turn

### Requirement: Engine multimodal delivery and remote transport
`proto/duq/engine/v2/engine.proto` `Part` SHALL carry optional `mime_type` (field 7) and `data` (field 8), and `internal/engine/remote` SHALL round-trip `dialog.Blob` parts over gRPC. Each engine adapter (`native`, `claude`, `antigravity`) SHALL deliver current-turn `dialog.Blob` parts natively (images, PDFs, inline UTF-8 text files, or binary placeholders), while `transcript` SHALL represent past attachments compactly in history.

#### Scenario: Pipeline: Remote engine round-trips blob parts
- **WHEN** `remote.Client` sends a `dialog.Message` containing a `dialog.Blob` part to `remote.Server`
- **THEN** the served engine receives the identical `Name`, `MimeType`, and `Data`

#### Scenario: Pipeline: Native engine encodes image and text file parts
- **WHEN** `native.Engine` runs a step whose user message contains an image `dialog.Blob` or a UTF-8 text file `dialog.Blob`
- **THEN** the Chat Completions request sends an `image_url` data URI for the image and inline text with filename metadata for the text file

#### Scenario: Pipeline: Claude engine sends image and document blocks
- **WHEN** `claude.Engine` runs a step whose user message contains an image or PDF `dialog.Blob`
- **THEN** the `stream-json` user message includes base64 `image` or `document` content blocks alongside text

#### Scenario: Pipeline: Antigravity engine sends ACP image and resource blocks
- **WHEN** `antigravity.Engine` runs a step whose user message contains an image or PDF `dialog.Blob`
- **THEN** the ACP `Prompt` request includes `acp.ImageBlock` or `acp.ResourceBlock` alongside `acp.TextBlock`

### Requirement: Outbound photos and files
`channel.MediaSender` SHALL define `SendPhoto` and `SendDocument` (with optional spoiler and reply target support via `channel.PhotoOptions` or `send_file` parameters `spoiler` and `reply_to`). `telegram.Channel` SHALL implement `channel.MediaSender` classifying non-429 4xx errors as `channel.ErrRefused`. The core SHALL offer `send_file` (`Consequences: false`) bounded by `DUQ_MEDIA_SEND_MAX_BYTES`.

#### Scenario: Pipeline: Telegram sends photo and document
- **WHEN** `telegram.Channel.SendPhoto` or `SendDocument` is called for a valid chat address
- **THEN** the adapter posts the multipart upload to `/sendPhoto` or `/sendDocument` and classifies non-429 4xx responses as `channel.ErrRefused`

#### Scenario: Pipeline: Model sends file and image via send_file tool
- **WHEN** the model calls `send_file` with a filename and `content` or `data_base64` (including optional `spoiler: true`) during a turn on a `channel.MediaSender`
- **THEN** the core delivers the image via `SendPhoto` (unless `as_document` is true) or the file via `SendDocument` within `DUQ_MEDIA_SEND_MAX_BYTES`

### Requirement: Multimodal image blobs in tool results without journal bloat
`tools.Result` SHALL carry `Blobs []tools.Blob` (`Name`, `MimeType`, `Data`), round-tripped via `duq.engine.v2.ToolResult.blobs` in `internal/engine/remote` and populated from `*sdk.ImageContent` in `internal/connectors/mcp`. Active steps SHALL emit `*mcp.ImageContent` in `internal/engine/mcpbridge` and a trailing `role: "user"` `image_url` message in `internal/engine/native`, while `events` `ToolResponse` parts keep only `[image: <mime>, <bytes> bytes]` notes.

#### Scenario: Pipeline: MCP client, remote engine, mcpbridge, and native engine deliver tool result image blobs
- **WHEN** an MCP tool or built-in tool returns a `tools.Result` containing text and an `image/jpeg` `tools.Blob` across `connectors/mcp`, `engine/remote`, `engine/mcpbridge`, and `engine/native`
- **THEN** `connectors/mcp` populates `Result.Blobs` with the decoded bytes, `engine/remote` round-trips `ToolResult.blobs`, `mcpbridge` delivers `*mcp.ImageContent` to `claude`/`antigravity` while recording only the compact `[image: image/jpeg, ...]` note in `Taken()` `ToolResponse` parts, and `native` sends the `role: "tool"` text followed by a `role: "user"` `image_url` data URI in the next completion request

### Requirement: Zero-base64 turn blob delivery via send_file
On `channel.MediaSender` turns, `agent` SHALL record non-empty `tools.Result.Blobs` per turn as `blob_1`, `blob_2`, ... (and `"latest"`), appending `[blob_id=blob_<n> mime=<mime> bytes=<len>]` to `Result.Content`. `send_file` SHALL accept `blob_id` (mutually exclusive with `content` and `data_base64`), default `mime_type` from `blob.MimeType`, and send raw bytes within `DUQ_MEDIA_SEND_MAX_BYTES`.

#### Scenario: Pipeline: send_file delivers turn tool blobs without base64
- **WHEN** tool calls in a `channel.MediaSender` turn return `tools.Result.Blobs` and the model invokes `send_file` with `blob_id` (`"blob_1"`, `"latest"`, unknown IDs, or conflicting payload fields)
- **THEN** `agent` appends `[blob_id=blob_<n> mime=<mime> bytes=<len>]` to each tool result, delivers matching blobs via `SendPhoto` or `SendDocument` using `blob.MimeType` when `mime_type` is omitted, isolates blobs across turns, and rejects unknown IDs, empty turn blobs, oversized payloads, or multiple payload sources
