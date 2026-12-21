## 1. The form and the answer

- [x] 1.1 The count of working code before
- [x] 1.2 The form, the walk of the Markdown into it and its rich blocks (D-1 to D-3), the tests of `formatted-answers` rewritten to the blocks
- [x] 1.3 The split over the form (D-4), with the tests of the scenarios of the split
- [x] 1.4 The answer and the draft sent from the form

## 2. The card and the choices

- [x] 2.1 The card as rich messages, with the test of the scenario `Pipeline: A card longer than one message is sent in parts with the buttons under the last` (D-5)
- [x] 2.2 The choices as one rich message, with the test of the scenario `Pipeline: Telegram sends the choices as one row of inline buttons` (D-5)
- [x] 2.3 The text with entities, `rich.go` and the limit of 4096 units leave

## 3. The rules

- [x] 3.1 The row of `internal/channel/telegram` in `AGENTS.md`
- [x] 3.2 Build, linter, unit tests, integration tests, `openspec validate --all --strict`; the count of working code is below the count before (D-7)

## 4. Production

- [ ] 4.1 Deploy and verify on the production installation: an answer with a list, bold, a code block and a table; its draft; a card of a connected server's tool, approved; `/engine` with its buttons
