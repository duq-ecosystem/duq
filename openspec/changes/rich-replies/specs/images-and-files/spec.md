# images-and-files Specification

## MODIFIED Requirements

### Requirement: Inbound photos and files
`channel.Inbound` SHALL carry inbound photos, files, and static sticker/animation frames as `Attachments []channel.Attachment` (`Name`, `MimeType`, `Data`) plus `AttachmentError` on size refusals. `telegram.Receive` SHALL download private `m.Photo`, `m.Document`, `m.Sticker` (or its static `Thumbnail`), and `m.Animation` (or its `Thumbnail`) bounded by `DUQ_MEDIA_MAX_BYTES` without stopping polling on oversized files.

#### Scenario: Pipeline: Telegram receives photo and document
- **WHEN** the owner sends a photo or a document in a private Telegram chat within `DUQ_MEDIA_MAX_BYTES`
- **THEN** `telegram.Receive` downloads the file via `getFile` and hands `channel.Inbound` with `Attachments` populated and any caption in `Text`

#### Scenario: Pipeline: Telegram rejects oversized attachment without stopping receive
- **WHEN** the owner sends a photo or document whose size exceeds `DUQ_MEDIA_MAX_BYTES`
- **THEN** `telegram.Receive` sets `Inbound.AttachmentError` without downloading the file and continues polling

### Requirement: Outbound photos and files
`channel.MediaSender` SHALL define `SendPhoto` and `SendDocument` (with optional spoiler and reply target support via `channel.PhotoOptions` or `send_file` parameters `spoiler` and `reply_to`). `telegram.Channel` SHALL implement `channel.MediaSender` classifying non-429 4xx errors as `channel.ErrRefused`. The core SHALL offer `send_file` (`Consequences: false`) bounded by `DUQ_MEDIA_SEND_MAX_BYTES`.

#### Scenario: Pipeline: Telegram sends photo and document
- **WHEN** `telegram.Channel.SendPhoto` or `SendDocument` is called for a valid chat address
- **THEN** the adapter posts the multipart upload to `/sendPhoto` or `/sendDocument` and classifies non-429 4xx responses as `channel.ErrRefused`

#### Scenario: Pipeline: Model sends file and image via send_file tool
- **WHEN** the model calls `send_file` with a filename and `content` or `data_base64` (including optional `spoiler: true`) during a turn on a `channel.MediaSender`
- **THEN** the core delivers the image via `SendPhoto` (unless `as_document` is true) or the file via `SendDocument` within `DUQ_MEDIA_SEND_MAX_BYTES`
