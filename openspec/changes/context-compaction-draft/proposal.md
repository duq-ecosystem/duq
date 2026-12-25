# Proposal: context-compaction-draft

## Why

When a turn triggers context compaction before the answer call, the summarising engine call runs without a watcher
(`req.Watch == nil`), often taking 20–40 seconds on large conversations. During that entire call no draft update is
sent after the initial empty `sendMessageDraft`, Telegram's 30-second draft expires, and Duq appears frozen in the
chat until the answer call begins.

## What Changes

- Add `Compacting bool` to `channel.Draft` so a channel adapter can render a compacting draft in its own visual style
  while keeping `internal/agent` free of platform formatting (`A-3`).
- Record compacting drafts distinctly in `channeltest.Channel.Draft` (`draft <address> <id> compacting: <thinking>`).
- In `internal/agent`, pass the turn's `drafter` into `fit` and `compact`: before each summarising call starts, emit
  `channel.Draft{Compacting: true}`, and set `req.Watch` on the summarising request to report the model's summarising
  progress (`m.Text()` when non-empty, else `dialog.Reasoning`) as `channel.Draft{Compacting: true, Thinking: progress}`
  with empty `Text`. When the answer call reports progress or completes, the same turn draft identifier (`t.seq`)
  transitions cleanly to the answer draft and final rich message.
- In `internal/channel/telegram`, render a `channel.Draft` with `Compacting == true` as `sendRichMessageDraft` holding
  a two-line `<tg-thinking>` block:
  1. Header line: cycling duck-preening frame (`🦆🪶`, `🪶🦆`, `🦆✨`, `✨🦆`, advancing every 12 runes of progress) +
     ` <b>Перебираю пёрышки памяти…</b>`.
  2. Rolling reflection line (once progress has words): `<br><i>…</i>` holding only the latest line of progress that
     has words after stripping Markdown block/inline markers, capped to 140 runes with `…` and HTML-escaped.

## What Is Stored

- Nothing: no new table, no new column, no journal event, and no secret. Drafts remain ephemeral in-memory turn state.

## What Is Deliberately Absent

- No timers, tickers, polling, or synthetic keep-alive loops (`A-18`): draft updates are driven exclusively by the
  start of compaction and real streaming reports from the engine's `Watch` callback.
- No extra chat messages sent or deleted: everything runs inside the turn's single `DraftID` (`t.seq`) and vanishes
  when the final `sendRichMessage` replaces the draft.
- No raw summary wall of text in the draft body: `Draft.Text` stays empty during compaction and `<tg-thinking>` shows
  at most one cleaned 140-rune rolling line below the header.
