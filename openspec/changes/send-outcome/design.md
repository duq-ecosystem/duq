## Context

**The draft.** `telegram.richDraft` made a draft's Markdown as `cutMarkdown(closeMarks(hardBreaks(text)))[0]`.
`closeMarks` and the seven functions under it (`blockOpeners`, `withoutOpeners`, `openMarks`, `lineMarks`, `opens`,
`nextMark`, `markAt`) guessed which marks of the last paragraph were open and closed them, and dropped the last
lines that only opened a block. The guess was a model of Telegram's parser, which nobody outside Telegram has; every
construct it missed was found on production as a refusal. In `internal/agent/live.go` a refusal became
`draftError`, which cancelled the model call by its cause (`context.WithCancelCause`), and `failure` made it the
turn's failure whatever the engine returned.

**The send.** `agent.turns.deliverAnswer` read `ctx.Err()` after a failed send: ended, the stop; alive, a failure
that closes the turn. `ledger.fail` and `approvals.prepare` asked the same question of a failed step and of a failed
call, and `Agent.Run` wrapped every part so that any error returned after the end of its context became nil. A
fifth copy, `forOwner` of `cmd/duq/main.go`, is about the installer's commands and is not touched. The Telegram
adapter's `Receive` asked it too, under a `nolint`.

## Structure

No package, table, variable, event or library is added. No timer, retry, queue, cache or limit is added.

| Name | What changes | Decision |
|---|---|---|
| `channel.Channel.Send` | Its error is `channel.ErrRefused` for a message refused for good; any other error is a message that did not arrive | D-3 |
| `channel.ErrRefused` | New: the one error value the port names | D-3 |
| `channel.Channel.Receive` | Returns the error of its context when it ends | D-5 |
| `channel.Drafts.Draft` | Returns nothing | D-2 |
| `channel.ErrDraftLater` | Goes | D-2 |
| `channeltest.Channel` | `Draft` returns nothing; `Receive` returns the context's error; `Fail` with an error that is `ErrRefused` is a refusal for good | D-2, D-3, D-5 |
| `telegram.fences` (`cut.go`) | New: the one reader of a code fence, taken line by line; `hardBreaks`, `openBlock` and `asWritten` ask it | D-1 |
| `telegram.asWritten`, `telegram.marks` (`draft.go`) | New, in place of `closeMarks`, `blockOpeners`, `withoutOpeners`, `openMarks`, `lineMarks`, `opens`, `nextMark`, `markAt` | D-1 |
| `telegram.Channel.Draft` | Logs a draft that is not shown, and returns nothing | D-2 |
| `telegram.Channel.Send`, `telegram.forGood` | Name the refusal for good | D-3 |
| `telegram.Channel.Receive` | Loops while its context lives and returns its error; the `nolint` goes | D-5 |
| `agent.draftError`, `agent.failure` | Go; the drafter has a context of its own, which `close` ends | D-2 |
| `agent.turns.deliverAnswer`, `deliver`, `advance` | The one place that reads the outcome of a send; `advance` stops at an answer that did not arrive | D-4 |
| `agent.ledger.fail`, `agent.approvals.prepare` | No question whether the context has ended | D-5 |
| `agent.Agent.Run` | Returns nil for the error of the ended context, by what the error is | D-5 |
| `journal.Journal.Append` | In an ended context appends nothing and returns the context's error; `journaltest.Contract` holds it, and the journal in memory keeps it as the one of Postgres already does | D-5 |

`internal/channel/telegram` imports `regexp` of the standard library as before. `internal/agent` imports nothing new.

Read for this design: Telegram's rich Markdown style, <https://core.telegram.org/bots/api#rich-markdown-style> (it is
compatible with GitHub Flavored Markdown, and its own example escapes `\#hashtag`); backslash escapes of CommonMark,
<https://spec.commonmark.org/0.31.2/#backslash-escapes> (any ASCII punctuation character may be escaped by a
backslash); the answer to a request of the Bot API, <https://core.telegram.org/bots/api#making-requests>
(`error_code`, and `retry_after` of a `429`).

## Decisions

- **D-1 The block being written is characters.** `asWritten` splits the answer at its last empty line that is outside
  a code block and has a line after it. What is before it is whole blocks, the same text the final message will
  hold, and is sent as it is. What is after it is the block the model is writing: each of its lines loses the white
  space it begins with, and every character of ASCII punctuation in it gets a backslash before it
  (`regexp` `[[:punct:]]`), so that it is a paragraph of characters whatever the model has begun: a mark, a list, a
  heading, a quotation, a table, a fence, a tag. A fence that is still open has no empty line outside it after its
  opening line, so a code block is characters until it is closed and an empty line follows. The line the model is
  on is never the boundary, so an answer that ends with one line break is not yet finished. `hardBreaks` and
  `cutMarkdown` then run over the result as they run over a final message.

  The cost, which the owner observes: bold, a list, a heading or a code block is drawn when its block is finished,
  and until then the owner reads its characters, marks included.

  *Rejected:* keeping the scanner and only letting a refused draft pass (D-2 alone): the scanner would stay, a guess
  about a parser nobody here has, and every miss would be a draft that stops moving. *Rejected:* finished lines in
  place of finished blocks: a mark may stay open across the lines of a paragraph, and a table with its header alone
  is not a table yet. *Rejected:* showing nothing of the block being written: an answer of one paragraph would show
  no word until it ends.

- **D-2 A draft has no outcome.** The application asks nothing of a draft's result, so the port returns none (`A-2`).
  The adapter knows why a draft was not shown and says it in its log: the error `telegram draft not shown` for any
  failure, the warning `telegram draft held` for a `429`, and nothing for a draft whose caller ended it
  (`context.Canceled`), which is how every turn ends its last draft. The drafter no longer cancels the model call:
  it derives its own context from the turn's and ends it in `close`.

  With D-1 no draft is refused for an unfinished construct. A draft can still be refused for what the model finished
  (a tag of HTML left open across an empty line, a block that holds nothing): that is one draft not shown and one
  line of the log, never a turn.

- **D-3 A send names one of two failures.** `channel.ErrRefused` is the error of a message the platform will never
  take; an error that is not `ErrRefused` is a message that did not arrive. The unnamed case is the one that loses
  nothing: an adapter that names no outcome leaves the answer to be sent again. The Telegram adapter names a refusal
  for good for an address that is no chat identifier, for a part that is not a message of the text, and for an
  answer of Telegram with a status from 400 to 499 other than 429. A `429`, a status of 500 and above, a call that
  got no answer within `DUQ_TELEGRAM_CALL_TIMEOUT`, and a call its context ended did not arrive.

  *Rejected:* a third return value of `Send`: an error value read by `errors.Is` is how this repository names an
  outcome (`journal.ErrDuplicate`). *Rejected:* two named values with an unnamed error as a defect: it would stop the
  core at a failed send, which `telegram-text-turn` forbids.

- **D-4 The outcome of a send is read in one place.** `turns.deliverAnswer`: `ErrRefused` logs the error `answer not
  delivered` and appends `answer.undelivered`; any other error logs the warning `answer did not arrive`, appends
  nothing and reports that the answer did not arrive. `advance` then returns to the runner, which waits for its next
  wake-up; the turn is still the first open one, so the next `advance` sends its answer from the message after the
  last `answer.part`, before any later turn. That is the order of turns and the delivery of an unsent answer after a
  start, which `telegram-text-turn` already states, with nothing added: the wake-up of an input is the only event.
  The core's stop needs no case of its own here: a send it cut short did not arrive.

  *Not added, and reported to the owner:* a retry by time. Without one, an answer that did not arrive waits for the
  owner's next message, a notice or a restart.

- **D-5 The stop is the error of the ended context, decided in `Run`.** Each part of `Run` (the runner, each
  channel's `Receive`) ends, when the core stops, with an error that is `context.Canceled`: the runner returns it
  from its wait, `Receive` returns it by its contract, and a port called in an ended context returns it. `Run` wraps
  each part once: an error that is `context.Canceled` is no error of `Run`; every other error is, also when it
  comes after the stop. The check is on the error (`errors.Is`), not on the clock.

  A step, an approved call or an append that the stop cut short must leave nothing in the journal. That holds
  without a question in the application, because the journal appends nothing in an ended context and returns its
  error: `ledger.fail` appends `turn.finished` with the step's error and gets the context's error back; `prepare`
  appends the call's outcome and gets it back. `pgx` refuses an ended context before it takes a connection
  (`puddle.Pool.Acquire`), and the journal in memory now does the same; `journaltest.Contract` holds both to it.

  *Rejected:* asking `ctx.Err()` in one helper called from four places: one rule, still four deciders, still decided
  by the moment. *Rejected:* a context with a cause of the core's own: a port returns `ctx.Err()`, not the cause.

## Risks

- A message Telegram posted but answered too late arrives twice when it is sent again. `telegram-text-turn` already
  allows the message that was on its way at a stop to arrive twice; D-4 widens it to a message that did not arrive.
- A platform that refuses a message with a status the adapter reads as "did not arrive", every time, keeps its turn
  open and the turns after it waiting. The log holds `answer did not arrive` at every attempt.
- A code block is plain lines without their indentation until it is finished (D-1).
