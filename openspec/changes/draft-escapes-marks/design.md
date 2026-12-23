## Context

`asWritten` gives Telegram the block the model is still writing as a paragraph of characters, so that nothing
unfinished reaches Telegram's parser (`send-outcome`, D-1). It did so by a backslash before every character of ASCII
punctuation. On the production installation every comma of such a block was shown with its backslash, and the full
stops beside them without one: Telegram takes the backslash away before some characters only, and its documentation
does not list them.

## Structure

No package, port, table, variable or library is added or removed. `internal/channel/telegram` keeps `regexp`.

| Name | What changes |
|---|---|
| `telegram.marks` (`draft.go`) | Matches the characters that write a mark of rich Markdown instead of all ASCII punctuation |

Read for this design: Telegram's rich Markdown style, <https://core.telegram.org/bots/api#rich-markdown-style> (its
syntax, from which the set is taken; its own example escapes a mark, `\#hashtag`); backslash escapes of CommonMark,
<https://spec.commonmark.org/0.31.2/#backslash-escapes>; list items of CommonMark,
<https://spec.commonmark.org/0.31.2/#list-items> (a list's number ends with `.` or `)`).

## Decisions

- **D-1 Only a character that writes a mark is escaped.** The set is read off the syntax the Bot API documents for
  rich Markdown, a character being in it when some construct begins with it or is delimited by it:

  | Character | What it writes |
  |---|---|
  | `\` | an escape |
  | `` ` `` `~` | a code span, a fence, strikethrough |
  | `*` `_` | emphasis, a list item, a rule |
  | `=` | marked text, a heading under its line |
  | `\|` | a spoiler, a table |
  | `$` | a formula |
  | `[` `]` | a link, media, a footnote, a task's box |
  | `<` `&` | a tag of HTML, an entity |
  | `#` `>` `+` `-` | a heading, a quotation, a list item, a rule |
  | `.` `)` | the end of a list's number |

  The characters that only continue a construct another character of the set begins need none: `!` before `[`, `(`
  after `]`, `:` in a table or a footnote, `^` after `[`, the quotation marks of a title. A comma, a semicolon, a
  question mark, `%`, `@`, `/`, `{`, `}` and `'` write nothing.

  The backslash before `*` and before `.` was seen taken away on production, and the documentation shows it before
  `#`. *Rejected:* the list of characters of the Bot API's `MarkdownV2`: it is the rule of another parse mode.
  *Rejected:* a position for each character: it is a model of the parser again.

## Risks

- Telegram may show the backslash before another character of the set, as it does before a comma. It is then one
  character of the block being written, seen until the block is finished, and the set loses that character.
