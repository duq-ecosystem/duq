# Proposal: compaction-zen-sticker

## Why

During context compaction, mutating the `<tg-thinking>` prefix on every few runes (pulsing characters at index 0,
rotating canned status phrases every two seconds, or shifting a sliding tail window on every token) causes Telegram
clients (especially Telegram Web) to wipe the draft back to character 0 and replay their typewriter animation, producing
continuous visual flicker.

## What Changes

- Embed a custom 60-FPS 512×512 `.tgs` Lottie animated sticker of Duq (`internal/channel/telegram/compaction.tgs`,
  6.2 KB, validated for `rlottie` / Telegram TGS) showing Duq in his backwards snapback cap and Wayfarer sunglasses
  levitating in a golden aura while memory cards and sparkles orbit in 2.5D.
- When a turn enters compaction in Telegram (`Draft` with `Compacting: true`), send `compaction.tgs` silently once
  (`sendSticker` with `disable_notification: true`) for that turn's draft, and delete that sticker message
  (`deleteMessage`) as soon as compaction ends (`Draft` with `Compacting: false` at the start of the answer call, or
  before `Send` / `SendVoice` / `SendApproval` posts to the chat).
- Render a calm, strictly append-only, deduplicated Rich Markdown draft caption underneath the sticker (outside
  `<tg-thinking>`, which Telegram Web collapses into a textless placeholder icon):
  - Fixed header `**Сжимаю контекст…**` at byte 0 that never changes.
  - As the model writes the summary (`m.Text()`), append completed section headings / paragraph leads as `  \n· _…_`
    lines (up to 6 lines, each cleaned of Markdown markers, truncated once to 72 runes, and escaped via `channel.Plain`)
    so every update is a strict byte-for-byte prefix extension of the previous one and zero characters are ever erased.
  - Skip `sendRichMessageDraft` calls while the rendered compacting caption has not changed since the last successful
    draft call for that `(chatID, draftID)`, avoiding redundant client DOM re-renders and rate-limit churn.
- In `internal/agent`, pass only `m.Text()` (the summary in the conversation's language, not internal reasoning) in
  `compactionDraftOf`, and emit an immediate non-compacting draft (`endCompaction`) when `fit` finishes and `answer`
  begins so the sticker vanishes promptly.

## What Is Stored

- Nothing in Postgres or the journal: the active sticker's `(draftID, messageID, lastText)` per chat lives only in
  process memory while the compaction call runs and is deleted when compaction ends.

## What Is Deliberately Absent

- No timers, tickers, or polling loops (`A-18`), and no artificial spinners or rotating canned phrases.
- No external sticker pack or Telegram Premium dependency: `compaction.tgs` is self-contained in the binary.
