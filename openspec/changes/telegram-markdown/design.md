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

## From the full reading of the adapter (every line, 21.12)

- **R-1** `channel.Approvals.ResolveApproval` loses its parameter `status`, which no adapter reads; the agent's call
  follows.
- **R-2** `takeCallback` moves beside `take`, and `badRequest` beside `apiError`: `approval.go` holds the approval
  card only.
- **R-3** `Receive` ends on what `rejectsToken` names (401 and 404), by that one function.
- **R-4** `Paired` and `Receive` poll by one helper with `PollTimeout+PollGrace`; the confirming call of `Paired`
  asks for one update.
- **R-5** `PollTimeout` is refused when it is not above zero, as the other numbers of the adapter are.
- **R-6** One length for Telegram's limit: UTF-16 units, in the split and in the draft's budget of the thinking;
  the test of the thinking's cut is repeated with a character outside the BMP.
- **R-7** `DUQ_TELEGRAM_API_URL` is written once.
- **R-8** Kept, with the reason: the draft pace is an exact sliding window (a token bucket allows a burst above
  Telegram's limit); `message is not modified` and `query is too old` are told apart by the description because the
  Bot API gives them one code.
- **R-9** Tests. Cut: `TestEveryMarkOfTheFinalMessageHasItsRichForm` (a copy of the format test, which this change
  removes with goldmark — what remains is one test per mark the adapter itself still decides, if any);
  the three interface assertions of `TestTheAdapterBuildsTheChannelFromItsVariables`, the rest merged into
  `TestAChannelBuiltWithACredentialUsesIt`; the three lines of `approval_test.go` that recompute the limit by the
  implementation's own function. Rewritten: one recording transport of the package in place of the six copies of
  the request reading; `TestTakeCallbackRejectChoiceAndUnconfirmedOnAcceptError` split in two tests named by what
  each shows; `TestA429HoldsTheDraftsOfTheChat` led through `Draft`; `TestCoreStopsWhenTelegramCannotBeAskedAtStart`
  renamed to what it shows and merged with `TestErrorOfACallDoesNotHoldTheToken`; the test of a variable not above
  zero checks that the error names the variable.
