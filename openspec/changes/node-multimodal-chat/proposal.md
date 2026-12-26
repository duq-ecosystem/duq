## Why

Paired node HUD users currently can only view unified conversation history and talk via Push-to-Talk/wake-word, with no way to type text messages or send/preview photos, video clips, audio files, or documents directly from the desktop overlay.

## What Changes

- Add `ClientService.SendMessage` (text + binary `MessageAttachment` blobs bounded by `DUQ_MEDIA_MAX_BYTES`) and `ClientService.GetTurnMedia` (raw turn media bytes), plus lightweight `MediaRef` metadata on `ActivityItem`.
- Extend `dialog.Part` (`IsAudio`, `IsVideo`), `engine/antigravity` media blocks, `channel/node` (`EnqueueInbound`, `MediaSender`), and `agent` (`intake` text modality on `node`, silent text reply delivery without `Speech.Converse`, and `SummarizeTurn` / `ExtractTurnMedia`).
- Enable keyboard focus on expanded Linux/Windows HUD overlays, add `POST /<token>/send` (`multipart/form-data` -> binary Protobuf) and `GET /<token>/media` on `HudServer`, and add the translucent multimodal composer & inline media previews to `internal/node/host/ui/*`.

## Impact

- Paired nodes become full multimodal text + voice + media channels in Duq's single unified session (`A-1`, `A-7`, `A-24`, `A-26`), with zero base64 media bloat over WebSocket.
