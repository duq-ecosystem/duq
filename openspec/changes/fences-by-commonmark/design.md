## Context

`fences` (`cut.go`) is asked by three callers, line by line: `hardBreaks` (is this line code, so that it gets no two
spaces), `asWritten` (is this empty line inside a block), `openBlock` for `cutMarkdown` (does the cut fall inside a
block, and which). It toggled on every line that begins with three backticks.

## Structure

No package, port, table, variable or library is added or removed.

| Name | What changes |
|---|---|
| `telegram.fences` | Keeps the opening line and the fence of the open block; `take` follows the rule of CommonMark |
| `telegram.fenceOf` | New: the fence a line begins with, and the rest of the line |
| `telegram.fence` (constant) | Goes |
| `telegram.cutMarkdown`, `telegram.openBlock` | Close a cut block by its own fence; the room of the closing line is that fence's |

Read for this design: fenced code blocks of CommonMark, <https://spec.commonmark.org/0.31.2/#fenced-code-blocks>;
GitHub Flavored Markdown, <https://github.github.com/gfm/#fenced-code-blocks> (the same rule); Telegram's rich
Markdown style, <https://core.telegram.org/bots/api#rich-markdown-style>.

## Decisions

- **D-1 The rule of CommonMark, for a block in no container.** A fence is a run of at least three backticks or at
  least three tildes, after at most three spaces. A fence of backticks opens a block only when the rest of its line
  holds no backtick (else the line is a paragraph with a code span). A block is closed by a fence of the same
  character, at least as long as the one that opened it, followed only by spaces and tabs; any other line, a
  shorter fence and a fence with an info string included, is a line of the code. A block not closed lasts to the end
  of the text.

- **D-2 A cut block keeps its own fence.** The part a cut ends inside a block ends with a line of that block's fence,
  and the next part begins with the block's opening line, or with the fence alone when that line is longer than half
  of `richLimit`, as before. The room of the closing line is taken from the part: `cutMarkdown` cuts again with that
  room, and once more when the earlier cut falls inside another block with a longer fence.

- **D-3 A fence longer than a quarter of `richLimit` is not carried over a cut.** A part in the middle of a
  block begins with the block's opening line, of up to half of `richLimit`, or with its fence, and ends with its
  fence; with a longer fence little or no room is left for the block's lines. A cut inside such a block is a cut of
  text. The bound is derived from
  `richLimit`; no variable.

## Risks

- What Telegram draws for `~~~` and for a longer fence was not read off Telegram. The rule is the one its
  documentation names; a block Telegram does not take as code is shown as the model wrote it, as before.
