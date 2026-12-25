## MODIFIED Requirements

### Requirement: The drafter shows the latest report, one call at a time
While a model call runs in a channel with drafts, the engine's watcher SHALL never wait for a draft; at most one
draft call SHALL be on its way, and the next one SHALL show the latest report, skipping those between. The turns
SHALL stop the drafter once, after the answer call returns and before the outcome is written. During a compaction call
its draft SHALL be `channel.Draft{Compacting: true, Thinking}`; during an answer call, `channel.Draft{Thinking, Text}`.

#### Scenario: Pipeline: A report during a slow draft does not block the engine
- **GIVEN** a draft call that has not returned
- **WHEN** the engine's watcher is called three times
- **THEN** each call returns at once, without waiting for the draft

## ADDED Requirements

### Requirement: A compaction is shown in the turn's draft while it runs
While a turn compacts earlier history in a channel with drafts, the Telegram channel SHALL send `sendRichMessageDraft`
on the turn's draft identifier with one `<tg-thinking>` block and no text outside it: line 1 SHALL cycle `🦆🪶`, `🪶🦆`,
`🦆✨`, `✨🦆` every 12 runes of `Thinking` before ` <b>Перебираю пёрышки памяти…</b>`, and when `Thinking` has a cleaned
non-empty line, `<br><i>` SHALL show only the latest such line, HTML-escaped and at most 140 runes ending with `…`.

#### Scenario: Owner sees the compaction in the draft before the answer
- **GIVEN** a running core whose context reaches the engine's request limit with the owner's next message
- **WHEN** the owner sends a message in Telegram and the turn compacts and answers
- **THEN** while the compaction runs the chat shows a thinking draft with `Перебираю пёрышки памяти…` and the rolling
  current line of the summary, and after the turn ends only the final answer remains in the chat with no
  `telegram draft not shown` in the core's log

#### Scenario: Pipeline: A compacting turn shows the compaction before and during the summarising call
- **GIVEN** an agent on a channel with drafts whose context reaches the limit with the owner's next message
- **WHEN** the owner sends a message, the summarising call reports reasoning and then summary lines, and the answer
  call reports and returns the answer
- **THEN** every draft call of the turn carries the turn's draft identifier: first a compacting draft before the
  summarising call reports, then compacting drafts with the reasoning and the summary text and no answer text, then
  the answer draft, and finally `Send` delivers the answer alone

#### Scenario: Pipeline: The compaction draft shows the preening header and only the latest cleaned line
- **WHEN** a compacting draft has empty `Thinking`, then multiline Markdown `Thinking` with headings, bullets,
  emphasis, HTML special characters, and a line longer than 140 runes
- **THEN** the empty compacting draft is `<tg-thinking>🦆🪶 <b>Перебираю пёрышки памяти…</b></tg-thinking>`, and each
  non-empty compacting draft cycles the preening frame by 12-rune steps and holds `<br><i>` with only the latest
  non-empty cleaned line, escaped and at most 140 runes ending with `…`, and `</i>` inside `<tg-thinking>`
