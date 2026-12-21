## Why

The Telegram adapter parses the Markdown of every text with goldmark and rebuilds it as blocks of a rich message:
516 lines that re-implement what the Bot API does itself, since a rich message can be given as Markdown
("compatible with GitHub Flavored Markdown where possible"). The owner decided to give the rendering to Telegram and
accepted that the look of answers changes.

## What Changes

- **BREAKING (look)**: every text Duq sends as Markdown is sent as the `markdown` of a rich message; Telegram renders
  it. Headings, lists, tables, thematic breaks and links look as Telegram draws them, not as Duq laid them out; HTML
  that Telegram knows in an answer is interpreted by Telegram.
- A draft is the Markdown of the answer so far, under Telegram's thinking element when there is reasoning.
- A long text is cut as text: after the last line break inside the limit; a fenced code block a cut falls in is
  closed and opened again. A mark other than a code block that a cut falls in is not carried over.
- An approval card stays blocks built directly, so nothing of a tool's description or arguments is parsed.
- goldmark, the parsing and the block model are gone.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `formatted-answers`: Telegram renders the Markdown.
- `live-answer`: a draft is Markdown under the thinking element.
- `telegram-text-turn`: a long text is cut as text.

## Impact

Code: `internal/channel/telegram` (`markdown.go` replaced by a cut of text, `telegram.go`, `draft.go`,
`approval.go`, `choice.go`), `.golangci.yaml`, `go.mod` (goldmark removed), `AGENTS.md`, `docs/architecture.md`.
Stored: nothing. Dependencies: one fewer. Not known before production, and verified there first: how Telegram draws
a draft whose Markdown has a mark not yet closed; if it refuses such a draft, the change is reverted and reported.
