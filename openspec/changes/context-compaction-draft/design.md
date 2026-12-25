# Design: context-compaction-draft

## Channel Port (`internal/channel` & `internal/channel/channeltest`)

- `channel.Draft` gains `Compacting bool`:
  - `false` (default): normal answer draft (`Thinking` is reasoning so far, `Text` is visible answer Markdown so far).
  - `true`: context-compaction draft (`Thinking` is summarising progress so far, `Text` is empty).
- `channeltest.Channel.Draft`:
  - When `d.Compacting` is `true`, records `"draft %s %d compacting: %s"` (`address`, `id`, `d.Thinking`).
  - When `d.Compacting` is `false`, records `"draft %s %d: %s | %s"` (`address`, `id`, `d.Text`, `d.Thinking`) as before.

## Application (`internal/agent`)

- `drafter` (`internal/agent/live.go`) stores `latest atomic.Pointer[channel.Draft]` and remembers the last pointer
  handed to `Drafts.Draft` so a consumed `changed` signal never sends the same state twice:
  - `startDrafter(ctx, drafts, address, id, initial)` starts with `&initial` (`channel.Draft{Compacting: true}` when a
    turn begins with compaction, `channel.Draft{}` when it goes straight to the answer call).
  - `beginCompaction()` (nil-safe on `*drafter`): stores `&channel.Draft{Compacting: true}` and signals `changed` when
    a subsequent compaction pass starts in the same turn.
  - `watchCompaction(m dialog.Message)` (nil-safe on `*drafter`): builds `compactionDraftOf(m)` — `Compacting: true`,
    `Thinking` set to `strings.TrimSpace(m.Text())` when non-empty and otherwise the trimmed concatenation of
    `dialog.Reasoning` parts, `Text: ""` — stores it in `latest`, and signals `changed`.
  - `watch(m dialog.Message)` (nil-safe on `*drafter`): stores `draftOf(m)` (`Compacting: false`) and signals `changed`.
  - `close()` (nil-safe on `*drafter`): cancels the drafter context and waits for `done`.
- `turns.ensureDraft(ctx, t, &live, compacting)` starts `live` lazily before the first model call of the turn (starting
  in compacting mode if `compact` runs first, or in normal mode if `answer` runs first, and updating an already-running
  `live` via `live.beginCompaction()` on a second compaction pass). Voice turns and channels without `channel.Drafts`
  keep `live == nil`.

## Telegram Adapter (`internal/channel/telegram/draft.go`)

- When `d.Compacting` is `true`, `richDraft(d)` returns `compactionRichDraft(d.Thinking)`:
  - Frame selection (stateless, deterministic): `frames := [...]string{"🦆🪶", "🪶🦆", "🦆✨", "✨🦆"}` indexed by
    `(utf8.RuneCountInString(d.Thinking) / 12) % len(frames)`.
  - Header: `frame + " <b>Перебираю пёрышки памяти…</b>"`.
  - Rolling line (`compactionLine(d.Thinking)`):
    - Scans `strings.Split(d.Thinking, "\n")` from last line to first for the latest line whose cleaned text is
      non-empty.
    - Cleaning (`cleanCompactionLine`): trims whitespace; ignores fenced-code markers (` ``` `, `~~~`) and horizontal
      rules (`---`, `***`, `___`); strips leading Markdown block prefixes (`#`, `>`, `- `, `* `, `+ `, numbered `1. ` /
      `1) `, task `[ ] ` / `[x] `); removes inline emphasis/code delimiters (`*`, `` ` ``, `__`, `~~`); collapses runs
      of whitespace to single spaces.
    - Caps the cleaned line to at most `140` runes (`139` runes trimmed of trailing space + `"…"` when longer) and
      escapes HTML special characters with `html.EscapeString`.
  - When the rolling line is empty, returns `<tg-thinking>` + header + `</tg-thinking>`.
  - Otherwise returns `<tg-thinking>` + header + `<br><i>` + line + `</i></tg-thinking>` (using Rich HTML `<br>`, since
    Telegram collapses raw line breaks inside block HTML tags such as `<tg-thinking>`).
- Existing rate limiting (`pace`) and `429` `retry_after` handling in `Channel.Draft` apply unchanged.
