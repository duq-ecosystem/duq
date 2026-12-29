# formatted-answers Specification

## MODIFIED Requirements

### Requirement: The Telegram adapter has one duty per file
`internal/channel/telegram` SHALL separate duties across focused files: `adapter.go`, `telegram.go`, `receive.go`, `pairing.go`, `send.go`, `cut.go`, `draft.go`, `approval.go`, `choice.go`, `progress.go`, and `rich.go` (reactions, quotes, edits, pins, polls, chat actions, stickers, and animations). `Send`, `SendChoices`, `SendApproval`, and `SendReply` SHALL send rich text exclusively via `sendRichMessage`.

#### Scenario: Pipeline: Every text and every card leaves the adapter by sendRichMessage
- **GIVEN** a Telegram channel talking to a transport of the test
- **WHEN** `Send`, `SendChoices`, `SendApproval`, and `SendReply` are called
- **THEN** each posts `sendRichMessage` and no other text-sending method of the Bot API
