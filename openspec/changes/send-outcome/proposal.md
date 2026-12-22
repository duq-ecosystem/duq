## Why

Two places of the core were repaired again and again, and each repair was laid over the one before. A place that
needs a second repair has its cause somewhere else; this change removes the two causes and the repairs over them.

- **The live draft, sixteen rewrites and repairs.** A draft is a beginning of a Markdown document, and the Telegram
  adapter gave it to Telegram's parser as a finished one. To make a beginning parse, the adapter guessed the finished
  document with a scanner of open marks written by hand, which grew by one construct for each refusal production
  found: closing the open marks, closing them before the cut, a single `$`, a line that only opens a block. And any
  refusal of a draft but a `429` failed the whole turn, so each miss of the scanner cost the owner an answer. A code
  fence was read in four places (`send.go`, `draft.go` twice, `cut.go`).
- **A failed send, nine repairs.** Whether a failure was the core's stop or a real failure was decided by asking, at
  the moment of the check, whether the context had ended: in the ledger, in the delivery, in an approved call and in
  `Run`, which turned any error that came after the end of its context into nil, a refusal of the journal included.
  The channel port did not tell a message refused for good from a message that did not arrive, so one fault of the
  network closed a turn with `answer.undelivered` and the answer was lost.

## What Changes

- **A draft shows only what Telegram is certain to draw.** The blocks the model has finished, those before the last
  empty line outside a code block, are sent as their Markdown; the block still being written is sent as its
  characters, every mark of it escaped. Nothing unfinished reaches Telegram's parser. The scanner of open marks and
  the rule of block openers go whole.
- **A draft has no outcome.** `Drafts.Draft` returns nothing. A draft the platform does not show is logged by the
  adapter, and the turn goes on to its answer. `ErrDraftLater`, the failure `the live answer could not be shown` and
  the cancelling of a model call by a draft go. **BREAKING** for the port `Drafts`.
- **One reader of a code fence** serves the cut, the line breaks and the draft.
- **A send names its outcome.** The error of `Channel.Send` is `channel.ErrRefused` for a message refused for good,
  and any other error is a message that did not arrive. The application reads that outcome in one place. A refused
  message closes its turn with `answer.undelivered`, as today. A message that did not arrive leaves its turn open,
  and the core sends it again before the next turn: when the next input arrives, or after the next start.
- **The core's stop is decided once, by what an error is.** `Run` returns nil for a part that ended with the error of
  the ended context, and returns every other error, whenever it comes. Nothing else in the application asks whether
  its context has ended: the journal appends nothing in an ended context, so what a stop cut short leaves nothing
  behind. `Channel.Receive` returns the error of its context when it ends.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `live-answer`: what a draft shows of the block being written, and what a draft that is not shown does to the turn.
- `telegram-text-turn`: what the core does with an answer that did not arrive, and how the core's stop is told from
  a failure.
- `channel-choice`: the outcome of `Send`, the port `Drafts` without an outcome, what `Receive` returns at its end.
- `formatted-answers`: the files of the Telegram adapter, and the error of an address that is no chat.
- `architecture`: the port `journal` in an ended context.

## Requirements of open changes this change builds on

No unarchived change on `master` modifies a requirement this change modifies; all are taken from `openspec/specs`.

## Impact

Code: `internal/channel` (`Send`'s outcome, `ErrRefused`; `Drafts.Draft` without an error; `ErrDraftLater` goes),
`internal/channel/channeltest`, `internal/channel/telegram` (`cut.go`: `fences`; `draft.go`: `asWritten` in place of
`closeMarks`, `blockOpeners`, `withoutOpeners`, `openMarks`, `lineMarks`, `opens`, `nextMark`, `markAt`; `send.go`:
the outcome of `Send`; `receive.go`: the end of `Receive`), `internal/agent` (`live.go`: `draftError` and `failure`
go; `turns.go`: the one place that reads a send's outcome; `ledger.go`, `approval.go`, `agent.go`: no question
whether the context has ended), `internal/journal` and `internal/journal/journaltest` (an append in an ended
context).

Stored: nothing new. No table, no event and no field of an event is added or changed; `answer.undelivered` keeps its
form, and its `error` begins with `the platform refused the message: `.

Dependencies: none added, none removed.

Deliberately absent:

- No retry on a timer, no pause, no count of attempts and no limit of them for a message that did not arrive: no
  spec names one. The message is sent again only when the runner next advances, at the next input or the next start.
  Until then the owner does not have the answer, and a platform that never takes the message keeps the turn open.
- No rule for any construct of Markdown in a draft, and no parser of Markdown: the block being written is characters.
- No outcome of an approval card or of a reply of the core by `ErrRefused`: a card that cannot be sent is closed as
  unshown and a reply is logged, as their specs say.
- No change of `forOwner` in `cmd/duq/main.go`, which ends an installer's command stopped by a signal with the
  status 130: it is the rule of `install`, about a command of the installer, not about the core.
