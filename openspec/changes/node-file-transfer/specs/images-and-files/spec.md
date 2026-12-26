## MODIFIED Requirements

### Requirement: Inbound photos and files
`channel.Inbound` SHALL carry inbound photos and files as `Attachments []channel.Attachment` (`Name`, `MimeType`, `Data`) and an optional `AttachmentError` when an attachment cannot be accepted (such as exceeding `DUQ_MEDIA_MAX_BYTES`). `telegram.Receive` SHALL download private `m.Photo` (largest resolution, `image/jpeg`) and `m.Document` bounded by `DUQ_MEDIA_MAX_BYTES` (default 20 MiB, matching Telegram Bot API `getFile`) without stopping the polling loop on oversized files.

#### Scenario: Pipeline: Telegram receives photo and document
- **WHEN** the owner sends a photo or a document in a private Telegram chat within `DUQ_MEDIA_MAX_BYTES`
- **THEN** `telegram.Receive` downloads the file via `getFile` and hands `channel.Inbound` with `Attachments` populated and any caption in `Text`

#### Scenario: Pipeline: Telegram rejects oversized attachment without stopping receive
- **WHEN** the owner sends a photo or document whose size exceeds `DUQ_MEDIA_MAX_BYTES`
- **THEN** `telegram.Receive` sets `Inbound.AttachmentError` without downloading the file and continues polling

### Requirement: Outbound photos and files
`channel.MediaSender` SHALL define `SendPhoto` and `SendDocument`. `telegram.Channel` SHALL implement `channel.MediaSender` using `SendPhoto` and `SendDocument`, classifying 4xx errors other than 429 as `channel.ErrRefused`. The core SHALL offer a built-in `send_file` tool (`Consequences: false`) wired per turn to `channel.MediaSender` bounded by `DUQ_MEDIA_SEND_MAX_BYTES` (default 50 MiB, matching Telegram Bot API).

#### Scenario: Pipeline: Telegram sends photo and document
- **WHEN** `telegram.Channel.SendPhoto` or `SendDocument` is called for a valid chat address
- **THEN** the adapter posts the multipart upload to `/sendPhoto` or `/sendDocument` and classifies non-429 4xx responses as `channel.ErrRefused`

#### Scenario: Pipeline: Model sends file and image via send_file tool
- **WHEN** the model calls `send_file` with a filename and `content` or `data_base64` during a turn on a `channel.MediaSender`
- **THEN** the core delivers the image via `SendPhoto` (unless `as_document` is true) or the file via `SendDocument` within `DUQ_MEDIA_SEND_MAX_BYTES`
