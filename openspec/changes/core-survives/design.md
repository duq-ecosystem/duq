## Context

The findings are those of the audit of `a3716e8`, each re-read on `master`: the stranger's reply and the fixed reply
return the send's error from `intake.accept`, which ends `Receive` and `Run`; `approvals.decide` returns the error
of `ResolveApproval`, and the Telegram adapter forgives only `message is not modified`; `approvals.prepare` runs the
call and appends `tool.executed` after it; `shown("")` reports a text to send; the adapter's `send` posts every
message of a text in one call; `events.data` is `jsonb`; the bot's HTTP client has no time bound; `turns.compact`
appends inside the path whose every error is written as the turn's failure; `receive.go` names an input by
`update_id`. All hold. One item of the plan is dropped, see "Dropped".

## Structure

| Package | What changes | Imports |
|---|---|---|
| `internal/channel` | `Channel.Send` posts one message of a text and reports whether a later one exists; the comments of `Inbound.ID`, `ApprovalCard.ID` state their contracts | unchanged |
| `internal/channel/channeltest` | `Send` of the double, by message: a test names how many messages a text is; `Choices()` stays, as a test of `internal/agent` calls it | unchanged |
| `internal/channel/telegram` | `send.go`: `Send` by message. `telegram.go`: the caller bounds a call. `adapter.go`: the variable. `receive.go`: the identifier of an input; the acknowledgement logged. `draft.go`: the limit, the `$`. `approval.go`, `cut.go`: removals | unchanged |
| `internal/agent` | `intake.go`, `command.go`: replies logged. `turns.go`: delivery by message, the undelivered answer, the compaction's append. `approval.go`: `tool.started`, the failed and the interrupted call, cards. `events.go`, `context.go`: the new events, their fold, the notices. `silence.go`: no text, nothing sent. `live.go`: the drafter | unchanged |
| `internal/journal`, `journaltest`, `postgres` | `Event.Time` goes; the contract suite gains the case of `\u0000` | unchanged |
| `internal/identity/postgres` | `Owner` is one query | unchanged |
| `internal/migrations` | `0003_events_json.sql` | unchanged |

No package, port, table, dependency or process is added. The port `channel.Channel` keeps three methods (`A-4`).
`internal/agent` still imports ports only; nothing in it names Telegram.

Ports. `channel.Channel.Send(ctx, address, text, part)` returns whether the text has a message after `part`, and an
error; a `part` that is not a message of the text is an error that names the part and the count, in the adapter and in
the double alike. `SendChoices`, `SendApproval`, `ResolveApproval`, `Draft` and the port `journal.Journal` keep their
signatures; `journal.Event` loses the field `Time`.

Stored. Three new event types and one new status, as `proposal.md` lists them with their reasons; their structs
are declared in `internal/agent/events.go` beside the others. The migration is one statement,
`ALTER TABLE events ALTER COLUMN data TYPE json USING data::json`, applied by goose at the start as `0001` and
`0002` are; it rewrites the table once and keeps every row. A row written as `jsonb` comes out in `jsonb`'s spelling
(keys in its order, a space after a colon); the fold reads both.

Configuration. `DUQ_TELEGRAM_CALL_TIMEOUT`, an `environment.Seconds`, read by the Telegram adapter with its other
variables and by the installer's check of a token. `deploy/compose.yaml` passes it to the core as
`${DUQ_TELEGRAM_CALL_TIMEOUT:?}`, as it does the adapter's other variables. Its lines in `deploy/.env.example`, after
`DUQ_TELEGRAM_POLL_GRACE`:

```
# Seconds, above zero, a call of the Bot API other than getUpdates may take.
DUQ_TELEGRAM_CALL_TIMEOUT=30
```

Libraries. `context.WithTimeout` of the standard library bounds a call
(https://pkg.go.dev/context#WithTimeout), inside the adapter's `caller`, the one `telegoapi.Caller` every call of
the bot passes (https://pkg.go.dev/github.com/mymmrac/telego/telegoapi#Caller). The identifiers are the Bot API's:
`Message.message_id`, "unique message identifier inside this chat", `CallbackQuery.id`, and `Update.update_id`,
whose next value "will be chosen randomly instead of sequentially" after a week without updates
(https://core.telegram.org/bots/api#update). `json` "stores an exact copy of the input text" and checks a Unicode
escape "only for syntactic correctness", where `jsonb` "rejects \u0000"
(https://www.postgresql.org/docs/18/datatype-json.html). Nothing is written by hand in place of a library.

## Decisions

- **D-1 The core's own replies.** `intake` gets the logger. One function sends a reply of the core and logs a
  failure as the error `reply not sent` with `request_id` and `error`; the stranger's reply, the fixed reply and
  the `Reply` given to a command use it, and it returns nil. An error of the identity, of the journal or of a
  command's `Run` is returned as before: it is the loss of the database.
- **D-2 One way to send a text.** `Channel.Send` posts the message `part`. `internal/agent` has one loop over it,
  from a message on, calling back after each message that has a later one; the replies and `Tell` run it from zero
  with no callback, the delivery of an answer runs it from the count of the turn's `answer.part` and appends
  `answer.part` in the callback. The Telegram adapter cuts the text anew on each call: the cut is a pure function
  of the text. `SendChoices` and `SendApproval` keep the adapter's `send` of all their messages.
- **D-3 The undelivered answer.** In the delivery, an error of `Send` while the context lives is logged as
  `answer not delivered` and appended as `answer.undelivered`; with the context ended it is returned as it is, as
  `ledger.fail` already tells a stop from a failure. The fold of `answer.undelivered` marks the turn answered, as
  `answer.delivered` does, and tells the model (D-5). No retry: an answer Telegram refuses for what it is would be
  refused again, and the turns behind it would wait for ever. An open turn whose channel the core no longer runs
  stays an error that names the turn and the channel: no channel can say why its send failed.
- **D-4 `tool.started`.** `approvals.prepare` appends it before the gate's `ExecuteApproved`. The fold keeps it on
  the turn. A turn that is decided `approved`, started so and without `tool.executed` runs nothing: nothing is
  appended to close it, and `approvalNotice` writes `interrupted` from that state, at the fold of `turn.started`,
  the same at every later start. An error of `ExecuteApproved` while the context lives becomes the `tool.executed`
  of an error result; with the context ended it is returned, and the next start finds the call interrupted.
- **D-5 Telling the model.** One method of the fold's state appends a user message to the context under a turn and
  ends the engine session, as a failed turn already does: an adapter with a session gives its runtime only the
  latest message, so a notice in an older place would not be read. `answer.undelivered` and an `approval.decided`
  of the status `unshown` use it.
- **D-6 Cards.** The approvals hold the one `channel.Approvals` of the default channel, which `agent.New` already
  requires; the map of channels with cards, `approvals.cards` and its two errors go. `decide` logs a failed
  `ResolveApproval` as `approval card not closed` and appends the decision. `show` logs a failed `SendApproval` as
  `approval card not shown` and appends `approval.decided` `unshown` with the error; the fold removes that approval
  from the open ones and from the cards its turn still owes, so the turn closes. The Telegram adapter still answers
  nil for `message is not modified`, and names no other text of an error.
- **D-7 No text.** `shown` reports nothing to send for a text that is empty or white space. The rule of
  `engine.ErrNoText` in `turns.call` is unchanged, so such a text reaches `shown` only with tool parts.
- **D-8 The time bound.** `caller.Call` bounds, by `context.WithTimeout`, a call whose context carries no deadline.
  The long poll carries its own (`updates` sets it from the two poll variables) and keeps it; every other call of
  the bot, the installer's `getMe` included, has none and gets this one.
- **D-9 The compaction.** `turns.compact` returns the record of the summary; `turns.step` appends it and returns an
  error of that append as it is, before the model call. Only an error of the summarising call is the turn's failure.
- **D-10 The identifier of an input.** `receive.go` sets `Inbound.ID` to `<chat id>/<message id>` for a message and
  `press/<callback query id>` for a press. An origin written before, `telegram:<update id>`, holds neither `/`, so
  no new origin equals an old one. The offset of the poll stays the update's.
- **D-11 The acknowledgement.** `takeCallback` logs an error of `answerCallbackQuery` and returns nil; the branch of
  the description `query is too old` goes. Its test, a press acknowledged too late, stays: the spec delta keeps its
  scenario `Pipeline: A press acknowledged too late is still taken`.
- **D-12 The draft.** `richDraft` takes from the limit the answer, the two tags and the empty line. The paragraph
  written with its entities is kept whole when it fits in that room; otherwise it is cut so that its escaped form fits:
  its first whole characters, each written as it is with its entities, as many as fit beside a closing `…`, then the
  `…`; nothing when not even the `…` fits. `markAt` loses `$`.

## Removals

Working lines, without comments and blank lines; an estimate, to be counted again in the pull request.

| What | Why it is not needed | Lines |
|---|---|---|
| `approvals.cards`, `Agent.cards`, the two errors (D-6) | cards go to the default channel only | 15 → 4 |
| `journal.Event.Time`, its scan and the double's clock | nothing reads it | −5 |
| the cut of a card's description over messages | a description is a tool's own short text; an over-long one fails the send and is told to the model (D-6) | −8 |
| `inputKinds`, `inputKind`, the five functions it names | a `switch` on the kind in the fold and in the turns | 50 → 28 |
| `drafter.stop` and the second `select` | the drafter stops by the cancelling of the model call's context, which `step` owns | 84 → 72 |
| `cutText` beside `cutMarkdown` | one loop cuts; the text of a card has no fence to keep | 42 → 34 |
| `decidedApproval` | the turn holds the approval and its status | −5 |
| `identity/postgres.Owner` in two queries | one query joins the owner and the accounts | 23 → 15 |
| `markdownParts` | called once, by `markdown` | −3 |
| `unshown` copying its slice | the turn's owed cards are a slice the fold shortens (D-6) | −2 |
| the branch `query is too old` (D-11) | every failed acknowledgement is logged | −3 |
| `approvals.prepare`'s `ledger.fail` (D-4) | a failed call is an outcome | −2 |

Tests: the tests of `internal/dialog/dialog_test.go` that compare a constructor or a marshalled value with a copy of
it go; the fixture of `internal/agent/events_test.go` that stores a part under `text` is written with `content`;
the builder of a pending approval that the tests of `internal/agent` repeat three times becomes one; the tests
`Undelivered answer stops the core`, `Message of a stranger is not kept` and
`Another failure of the acknowledgement leaves the update unconfirmed` go with their scenarios.

Measured on the branch: the working lines of the touched packages go from 2441 to 2495, 54 more. The removals of
the table took fewer lines than estimated, `channeltest.Choices` stays, and the cut of a thought by whole characters
(D-12) and the test double's `Send` by message take more than estimated; the error of a channel the core does not run stays, and a part outside the text is an
error. The pull request states, per package, the
requirement each remaining added block serves.

## Dropped

- `telegoutil.ParseCommand` in place of `command` in `receive.go`: the library's function reads the text alone;
  `start-signal` defines a command by Telegram's `bot_command` entity at offset 0 and has the scenario
  `A slash without the platform's mark is no command`. The hand-written reading of the entity stays.

## Risks / Trade-offs

- An answer that fails once, on a network fault, is not sent again by the core: the owner gets it only when the
  model, told at the next turn, repeats it. → The owner's decision is that the model decides; a retry is a
  mechanism nobody named.
- The message on its way when the core stopped may arrive twice. → As before for a whole answer; now one message.
- The migration rewrites `events` under a lock at the first start of the new version. → One table of text rows;
  the core is not serving yet.
- `Send` cuts a long text once per message. → A text of n messages is cut n times, each a pass over at most a few
  hundred kilobytes.

## Open Questions

Recommended answers are written into the specs; the owner may change the wording or the number:

1. The words the model reads for an interrupted call, an undelivered answer and an unshown card.
2. `DUQ_TELEGRAM_CALL_TIMEOUT=30`.
3. A failed send of an answer is told to the model and not sent again by the core while it runs.
4. A card that cannot be shown closes its approval as `unshown`; the model may ask again.
