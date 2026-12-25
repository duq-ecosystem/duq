# Proposal: compaction-zen-sticker

## Why

During context compaction, two static Unicode emojis and a fixed header inside `<tg-thinking>` neither provide a real
character animation during silent prompt prefill nor keep the caption alive when a summary paragraph grows past 140
characters on a single line.

## What Changes

- Embed a custom 60-FPS 512×512 `.tgs` Lottie animated sticker of Duq (`internal/channel/telegram/compaction.tgs`,
  6.2 KB, validated for `rlottie` / Telegram TGS) showing Duq in his backwards snapback cap and Wayfarer sunglasses
  levitating in a golden aura while memory cards and sparkles orbit in 2.5D.
- When a turn enters compaction in Telegram (`Draft` with `Compacting: true`), send `compaction.tgs` silently once
  (`sendSticker` with `disable_notification: true`) for that turn's draft, and delete that sticker message
  (`deleteMessage`) as soon as compaction ends (`Draft` with `Compacting: false` at the start of the answer call, or
  before `Send` / `SendVoice` / `SendApproval` posts to the chat).
- Make the `<tg-thinking>` draft caption underneath the sticker genuinely live:
  - Line 1 pulses an orbital sparkle indicator (`✦ · ·`, `· ✦ ·`, `· · ✦`, advancing every 12 runes) and rotates
    through living duck-zen status phrases every 36 runes (`Ухожу в утиный дзен…`, `Перебираю карточки прошлых ходов…`,
    `Отсеиваю лишний шум из памяти…`, `Складываю важные факты по полочкам…`, `Прессую историю в кристалл контекста…`,
    `Навожу порядок в чертогах разума…`).
  - Line 2 (`<br><i>…</i>`) shows a sliding tail teleprompter window (latest 96 runes of the latest cleaned line,
    snapped to a word boundary after `…`) so long single-line paragraphs keep moving on every streamed chunk instead of
    freezing at the first 140 characters.
- In `internal/agent`, accumulate reasoning + summary text monotonically in `compactionDraftOf` and emit an immediate
  non-compacting draft (`endCompaction`) when `fit` finishes and `answer` begins so the sticker vanishes promptly even
  before the answer's first token arrives or on a `NO_REPLY` turn.

## What Is Stored

- Nothing in Postgres or the journal: the active sticker's `(draftID, messageID)` per chat lives only in process memory
  while the compaction call runs and is deleted when compaction ends.

## What Is Deliberately Absent

- No timers, tickers, or polling loops (`A-18`): the 60-FPS character motion runs natively on the client via `.tgs`
  Lottie, and caption updates follow real engine stream events.
- No external sticker pack or Telegram Premium dependency: `compaction.tgs` is self-contained in the binary.
