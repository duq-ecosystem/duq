# Tasks: rich-replies

## Implementation

- [x] Declare optional stdlib-only `RichActions`, `StickerSender`, `ReplySender` interfaces and `Inbound` message/reply/reaction/media metadata in `internal/channel`, plus `channeltest` double and contract scenarios (`<= 5` methods per interface, `A-4`)
- [x] Implement `internal/channel/telegram/rich.go` (`React`, `Edit`, `Pin`, `SendPoll`, `SendAction`, `StickerSet`, `SendSticker`, `SendAnimation`, `SendReply` with `ReplyParameters` & `Quote`) and optional photo `HasSpoiler` support
- [x] Extend `internal/channel/telegram/receive.go` to populate `MessageID`, `ReplyToMessage`/`Quote`/`ForwardOrigin` context, `message_reaction` updates, `say:<label>` choice callbacks, and static image frames + metadata for inbound `Sticker` and `Animation` messages
- [x] Implement built-in `chat_action` tool (`Consequences: false`) in `internal/agent/rich.go`, wire per-turn context senders and `[message_id: ...]` / quoted reply framing in `turns.go`, `intake.go`, and `context.go`, and add `spoiler`/`reply_to` options to `send_file`
- [x] Add capability-gated `Rich` line to `internal/persona` within `MaxAgentBytes <= 3600` and verify unit + contract + spec tests (`go test -short -race -count=1 ./...` and `golangci-lint run`)

## Production verification

- [ ] Deploy to production and verify in live Telegram: emoji reactions (`setMessageReaction` + inbound `message_reaction`), quoted replies (`ReplyParameters` with `Quote`), spoilers and expandable blockquotes, polls/edits/pins, inbound sticker/GIF multimodal understanding, and outbound sticker/GIF delivery (`A-13`)
