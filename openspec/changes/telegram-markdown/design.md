## Decisions

- **D-1 One cut.** `cut(text string, limit int) []string` (in place of `markdown.go`) returns the parts of text of
  at most limit UTF-16 code units by the rule of the spec. `fenced bool` asks for the fences: a part that ends
  inside a fenced code block (an odd number of lines that begin with the fence so far) ends with a line of the fence,
  and the next begins with the fence's opening line; the room for those lines is taken from the limit.
- **D-2 Send.** `send(ctx, chatID, markdown, markup)` posts `InputRichMessage{Markdown: part}` for each part of
  `cut(markdown, richLimit, true)`, the markup under the last. `Send` and `SendChoices` give their text as it is.
- **D-3 Draft.** `richDraft`: the first part of the answer; before it, when the reasoning has a paragraph that fits,
  `<tg-thinking>` + `html.EscapeString(paragraph)` + `</tg-thinking>` and an empty line. The limit counts the
  paragraph and the part, as the spec states.
- **D-4 Card.** `SendApproval` builds `telego.InputRichBlock` values directly: a paragraph of the name in
  `RichTextBold` and the description plain; for each part of `cut(arguments, richLimit - the heading's units, false)`
  one message whose last block is a pre-formatted block of the language `json`; the heading is in the first.
- **D-5 Gone.** The types `block`, `run`, `mark`, the writer, `format`, `split`, `part`, `rich`, `richText`, `wrap`,
  `trim`, `textOf`; goldmark from `go.mod` and from `.golangci.yaml`; the tests of the removed layout. The tests of
  the cut, of the draft and of the card replace them.
- **D-6 The Bot API** is read at `https://core.telegram.org/bots/api#rich-message-formatting-options` before the
  code: the thinking element, the limits and the fields are taken from it. Where the page disagrees with this
  design, the executor stops and reports.

## Risks

Telegram's treatment of an open mark in a draft is not documented. The production scenario `A draft with an open
mark is shown` is verified first after the deployment; a refusal reverts the change.
- **D-7** `draft.go`: the pace is asked before the draft is built; a draft that must wait builds nothing.
