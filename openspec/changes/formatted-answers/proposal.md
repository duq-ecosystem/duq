## Why

On the production installation the greeting of `0.0.0.0` reached the owner in Telegram as raw markup:
`- **Talk to me in Telegram**: write in plain text and I answer.`, the asterisks visible. The model writes its answers
in Markdown, and the Telegram adapter sends every answer as plain text, so every mark of Markdown is shown as the
characters that write it. The owner requires that formatting in Duq's answer is shown in Telegram as formatting, never
as raw markup characters, and that an answer Telegram would refuse because of its formatting is not lost.

## What Changes

- The channel port states that the text an adapter sends is Markdown (CommonMark with GitHub's tables,
  strikethrough, task lists and bare links), and that the adapter shows its formatting as its platform can.
- The Telegram adapter parses the answer with `github.com/yuin/goldmark` and turns it into the text the owner reads
  and the Bot API's `MessageEntity` list of that text: bold, italic, strikethrough, inline code, code blocks with their
  language, links, block quotations. A heading becomes a bold line, a list item a line under `•` or its number, a task
  a line under `☐` or `☑`, a table a code block of aligned columns, a thematic break the line `———`.
- `sendMessage` carries the text and its `entities`, never `parse_mode`. Telegram parses nothing, so no formatting
  can make it refuse the message; the entities obey the nesting rules of the Bot API.
- The splitting of a long answer cuts the text as before and cuts every entity across a cut into one entity in each
  part, so a bold run or a code block that a cut falls in is bold or a code block in both messages.
- The version is not raised: this is a defect of `0.0.0.0`.

## What is stored

Nothing. The journal keeps the model's answer as the model wrote it; the conversion happens only when the adapter
sends it.

## What is deliberately absent

- No `parse_mode` (`MarkdownV2` or `HTML`), no escaping of the answer, and no second sending of a refused message as
  plain text: entities leave Telegram nothing to parse, so there is no refusal for a fallback to catch.
- No change of the engine, the agent, the journal, the system text or the prompt: none of them learns of Telegram.
- No underline, spoiler, custom emoji, mention or expandable quotation: Markdown has no mark for them.
- No image is sent as a photo; an image is shown as its alternative text linked to its address.
- No distinction of heading levels, no syntax check of a code block's language.
- No raw HTML of the answer is interpreted; it is shown as written.

## Capabilities

### New Capabilities

- `formatted-answers`: what the owner sees in Telegram for each mark of Markdown in Duq's answer.

### Modified Capabilities

- `telegram-text-turn`: the answer is sent with entities instead of as plain text; the splitting of a long answer
  keeps the formatting of both parts.

## Impact

- `internal/channel/channel.go`: the comment of `Send`.
- `internal/channel/telegram`: the new file `markdown.go` (the conversion and the splitting of a formatted text), its
  tests; `send` in `telegram.go` sends each part with its entities; the old `Split` of plain text is replaced.
- `go.mod`, `go.sum`: `github.com/yuin/goldmark` v1.8.8.
- `.golangci.yaml`, `docs/architecture.md` (`A-3`): goldmark only in `internal/channel/telegram`.
- `AGENTS.md`: the row of `internal/channel/telegram` names the formatting.
- `docs/capabilities.md`: the row of `formatted-answers`.
