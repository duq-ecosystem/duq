# Proposal: failures-seen

## Why

The owner ruled on 2026-12-23 that whenever Duq does something and an error comes back, Duq must see that error and
decide itself what to do next. Today, failure handling depends on where the failure happened:

- A failed send of an answer or an unshown approval card enters the journal, but the runner only works on open turns,
  and a failed send closes its turn, so nothing acts on it until the owner writes again.
- A failed removal of an approval card's buttons, a failed command reply, or a failed fixed reply `Only text messages
  are supported.` only goes to the log, never to the model.
- A failed command tells the owner and logs, never the model.
- A tool call of the model that returns an error of the core (`tools.Tool.Call` returning `err`) fails the entire turn,
  whereas an approved tool call turns that error into an error result for the model.

This reverses the earlier decision in `answer-failure` and `telegram-text-turn` that "no model call is made for the
failure", while keeping the rule that **the core itself never sends a failed message again**.

## What Changes

- Unify failure handling under one rule:
  1. When the model called a tool, a non-cancellation error from `Call` becomes `tools.Result{Content: err.Error(),
     IsError: true}` inside the turn, logged as `tool call failed`. Both normal and approved calls share one helper.
  2. When nobody is waiting for the outcome (failed answer send, unshown approval card, unclosed card buttons, failed
     command, failed command reply, or failed `onlyText` fixed reply to the owner), the failure enters the journal and
     the model's context at once; if no model call follows by itself, the core starts a turn of the kind `notice` with
     origin `failure:<seq>`.
  3. Only the end of the core's context and a failure of the journal end the runner.
- Add `channel.Recovery` to `internal/channel` so Telegram signals `Recovered()` when a `getUpdates` poll succeeds after
  a prior failure, preventing an endless loop of failed failure-notification turns while the platform stays down.
- Document the complete table of failures (where every kind of failure goes) in `telegram-text-turn`.

## What Is Stored

- No new table and no new column.
- One new event type in `events`: `fault.noted` with `data` `{"action":"<what the core did>","error":"<text>"}`,
  appended in the same `Append` as the event that follows it (`turn.finished` of a command or `approval.decided` of a
  card).
- A failed `onlyText` reply to the owner appends `input.received` of kind `notice` with origin
  `failure:<channel>:<message id>`.

## What Is Deliberately Absent

- No automatic resend, no retry queue, no timer, and no error bus. The journal is the queue (`A-7`).
- No model call for a stranger's failed reply: a stranger must not be able to start a model call.
