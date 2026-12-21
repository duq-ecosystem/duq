## Context

`internal/channel/telegram` holds `markdown.go` (goldmark's tree into a text with entities, and `split`), `rich.go`
(entities back into blocks), `approval.go` (the card as a text with entities, `sendMessage`), `choice.go`
(`sendMessage` with entities). `SendRichMessageParams` of telego takes `ReplyMarkup`.

## Goals / Non-Goals

Goal: one form between the Markdown and the Bot API, less code, the same look. Non-goal: any change of what a kind
of Markdown is shown as.

## Decisions

### D-1. The form

A text is a list of blocks. A block is a paragraph, a pre-formatted block with its language, or a quotation. The
text of a block is a flat list of runs; a run is a string with its marks: bold, italic, strikethrough, code, and the
address of a link. A quotation holds the runs of one paragraph, as a quotation of the Bot API did before: code and
a quotation inside it end it, and it opens again after them. No offsets and no UTF-16 positions are kept in the form.

### D-2. From Markdown to the form

One walk of goldmark's tree (CommonMark with GFM, as today) writes runs with the marks open at that point. A run of
code carries the mark code alone, so a mark around code covers the text around it. A link inside a link and a
quotation inside a quotation keep today's result: the inner one closes the outer, which opens again after it.
Consecutive blocks that are not pre-formatted or quotations are one paragraph, separated as today: by an empty line,
or by a line break inside a list. A heading is its text bold; a list item starts with its bullet or number and
indent; a task shows its box; a table is a pre-formatted block of aligned columns; a thematic break is `———`; a link
that is not a web address is `label (address)`; HTML is written as its characters. All as `formatted-answers`
states.

### D-3. From the form to the Bot API

A paragraph is `InputRichBlockParagraph` whose rich text is its runs, each wrapped by the rich text of its marks,
adjacent runs of one mark under one wrapper where today's output has one; a pre-formatted block is
`InputRichBlockPreformatted`; a quotation `InputRichBlockBlockQuotation`. A paragraph loses the line breaks at its
ends and is left out when nothing remains, as today.

### D-4. The split

The length of a text is the number of UTF-16 code units of its blocks' text, the separators between blocks counted
as today's two line breaks. A text longer than the limit is cut after the last line break inside the limit, or at
the limit when there is none, never inside a surrogate pair; a run, a paragraph, a pre-formatted block or a
quotation the cut falls in continues in the next message as a run or a block of the same kind and marks. The texts
of the messages joined are the text of the whole.

### D-5. The card and the choices

`SendApproval` builds the card in the form: a paragraph of the tool's name bold and, when there is one, a line break
and the description; when there are arguments, a pre-formatted block of them with the language `json`. It is split
by D-4 at 32768 units and each part is sent with `sendRichMessage`, the buttons as `reply_markup` of the last, whose
identifier is returned. `SendChoices` renders its text by D-2 and sends one `sendRichMessage` with the row of
buttons as `reply_markup`. `ResolveApproval` is unchanged. The constant of 4096 units, `sendMessage`, the type of a
text with entities and `rich.go` leave.

### D-6. The tests

The tests that assert a text with entities are rewritten to assert the blocks sent, one test per scenario as today;
the tests of the transport assert `sendRichMessage` for a card and for choices. A test is first seen failing against
the code before this change where the behaviour is new: the card and the choices as rich messages.

### D-7. The measure

The count of working code is taken before and after by the command of `duplicate-removal`. The change is kept when
the count is lower; when it is not, the work stops and is reported with both counts.

## Risks / Trade-offs

A rich message with buttons may be shown or edited otherwise than a plain one: verified on the production
installation by the scenarios of a card and of `/engine`.

## Migration Plan

None. A card sent before the deployment keeps its buttons: a press and the clearing of buttons address a message by
its identifier.

## Open Questions

None.
