## Context

`internal/channel/telegram` sends every text with `sendMessage` as plain text, cut by `Split` into parts of at most
4096 UTF-16 code units. The model writes Markdown, so the owner reads its marks as characters. The Bot API
(<https://core.telegram.org/bots/api#formatting-options>, Bot API 10.5) offers two ways to format a message:
`parse_mode` (`MarkdownV2` or `HTML`), which Telegram parses and refuses with an error when the markup does not parse,
and `entities`, a list of `MessageEntity` (type, offset and length in UTF-16 code units, `url` of a `text_link`,
`language` of a `pre`) over a text Telegram does not parse. Its nesting rules: two entities that share characters are
one inside the other; bold, italic, underline, strikethrough and spoiler can contain and be part of any entity except
`pre` and `code`; block quotations do not nest; all other entities do not contain each other.

## Goals / Non-Goals

**Goals:** every mark of Markdown the model writes is shown by Telegram as formatting; no formatting can make
Telegram refuse a message; a split keeps the formatting of both parts; the channel port, the agent and the engine stay
free of Telegram.

**Non-Goals:** formats Markdown does not have (underline, spoiler, mentions); sending images; changing what the model
is asked to write.

## Decisions

### D-1. The port: an adapter sends Markdown

The comment of `channel.Channel.Send` states that text is Markdown (CommonMark with GitHub's tables, strikethrough,
task lists and bare links), and that the adapter shows its formatting as its platform can, never as the characters of
the marks. Nothing else of the port changes; the agent keeps passing the answer as the model wrote it.

### D-2. Entities, not parse_mode

`send` passes `telego.SendMessageParams{ChatID, Text, Entities}` and no `ParseMode`. Telegram parses nothing, so a
message is not refused for its formatting, and the answer needs no escaping. Rejected: `MarkdownV2`, whose syntax
differs from CommonMark (`*` is bold, every `.`, `-`, `!` must be escaped) and whose parse errors refuse the message;
`HTML`, which accepts only a subset of tags and refuses a message whose tags do not parse. A refusal there would need
a second sending as plain text, a fallback `AGENTS.md` forbids.

### D-3. The library: goldmark v1

`github.com/yuin/goldmark` v1.8.8 parses the answer: CommonMark 0.31.2 compliant, the most used Markdown parser in Go,
standard library only, released 2026-12-16; its maintenance policy keeps fixing the major version before the latest.
v2 is not chosen: its README calls it early in its release. The parser is `goldmark.New(goldmark.WithExtensions(
extension.GFM))` (tables, strikethrough, linkify, task lists). goldmark is imported only by `internal/channel/telegram`
(`A-3`, a depguard rule). Its HTML renderer is not used; telego's `MessageEntity` is the output.

### D-4. The conversion: `format(markdown string) formatted`

`formatted` is `{Text string; Entities []telego.MessageEntity}`. `format` parses the answer and walks the AST once,
depth first, writing the text into a `strings.Builder` and counting its UTF-16 code units, so an offset is the count when
the entity opened and a length the count when it closed minus the offset. Per node:

| Node | Text written | Entity |
|---|---|---|
| `Text` | the segment with backslash escapes removed (`util.UnescapePunctuations`) and entity references resolved (`util.ResolveNumericReferences`, `util.ResolveEntityNames`); `\n` after a soft or hard line break | — |
| `String` | its value | — |
| `Emphasis` level 1 / 2 | children | `italic` / `bold` |
| `Strikethrough` | children | `strikethrough` |
| `CodeSpan` | its segments as written, a line end as a space | `code` |
| `FencedCodeBlock`, `CodeBlock` | its lines, the last line end dropped | `pre`, `language` the first word of the fence's info |
| `Link`, `Image` with `http`/`https` destination | children (an image: its alternative text) | `text_link`, `url` the destination |
| `Link`, `Image` with another destination | children, then ` (<destination>)` | — |
| `AutoLink` | the address as written | `text_link` when it is a web address, `url` the address, `http://` before a `www.` address |
| `Heading` | children | `bold` |
| `Blockquote` | children | `blockquote` |
| `List`, `ListItem` | an item: three spaces per enclosing list beyond the first, then `• ` or `<number>. `, then children | — |
| `TaskCheckBox` | `☐ ` or `☑ ` | — |
| `Table` | rows of D-5 | `pre` |
| `ThematicBreak` | `———` | — |
| `HTMLBlock`, `RawHTML` | its lines or segments as written | — |
| `Paragraph`, `TextBlock`, `Document` | children | — |

A block that has a previous sibling is preceded by `\n` when its parent is a `List` or a `ListItem` and by `\n\n`
otherwise; the separator is written before its entity opens, so no entity starts with a line break, and an entity that
closes right after a separator ends before it, so no entity ends with one. An entity of length 0 is not emitted. A `ListItem`'s number is the list's `Start` plus the item's index.

A destination counts as a web address when `net/url.Parse` returns a URL whose scheme is `http` or `https` and whose
host is not empty.

### D-5. Tables

A table is written as one `pre` of its rows: each cell's text is the text `format` writes for its children, its
entities dropped; a column's width is the largest number of runes of its cells; a cell is padded with spaces to its
column's width; cells are joined by ` | ` and trailing spaces of a row are removed; under the header row a line of
`-` of each column's width joined by `-+-`.

### D-6. Nesting by the Bot API's rules

`format` keeps a stack of the open entities. Opening a `code` or `pre` closes every open entity at the current offset
and reopens each of them after the code closes; opening a `text_link` or a `blockquote` does the same to the open
`text_link` and `blockquote` entities. So code is never part of another entity, links and quotations never contain
each other, and bold, italic and strikethrough contain anything else. The entities are sorted by offset.

### D-7. The split of a formatted text: `split(m formatted, limit int) []formatted`

The cut is the rule of the old `Split`: after the last `\n` inside the limit, else at the limit, one unit earlier when
that falls inside a surrogate pair. Every entity that overlaps a part is clipped to the part and rebased to the part's
start; a clipped entity of length 0 is dropped. `send` sends the parts in order with `messageLimit` 4096 and stops at
the first failed call, as before. `split` replaces the exported `Split`, which nothing else uses.

### D-8. Where the conversion happens

`Channel.send` calls `format` then `split`; `Send` and the fixed reply both go through it. The journal and the agent
keep the model's text; the next start of the core sends a not delivered answer again through the same conversion.

## Risks / Trade-offs

- A rule of the Bot API that the documentation does not state could still refuse a message with entities. The design
  follows every documented rule; the scenarios are verified in the real Telegram.
- The columns of a table align by runes; wide characters (CJK, emoji) misalign them in a monospace font.
- A soft line break stays a line break, unlike CommonMark's HTML; in a chat the model's line breaks are meant.

## Testing

Unit tests beside the code, no Telegram:

- `format` per requirement of `formatted-answers`: the text and the exact entities of every scenario's answer, with
  UTF-16 offsets checked on a text with an emoji before the entity.
- Nesting: code inside bold, a link inside a quotation, a quotation inside a quotation; every pair of entities in the
  output obeys the Bot API's rules.
- `split`: the two scenarios of plain text, the code block and the bold line of the `telegram-text-turn` delta, and an
  entity wholly in the second part rebased.

On production, by a person in the real Telegram: every scenario of both deltas.
