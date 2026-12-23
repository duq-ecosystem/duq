# Design: failures-seen

## Rule of Failures

An error belongs to whoever caused the action:
1. The model called a tool: the error is the result of the call, inside the turn.
2. Nobody waits for the outcome: the failure is an event of the journal, the model's context holds it at once, and if no
   model call follows by itself, the core starts one.
3. Only the end of the core's context and a failure of the journal end the runner.

## Table of Failures

Every kind of failure in Duq is routed according to this table:

| Failure | Goes to |
|---|---|
| Any call of a tool | the model, as the result of the call |
| An answer, a card, the buttons, a command, its reply, the fixed reply to the owner | the model, by `fault` or the origin `failure:` |
| The end of a sign-in | the model, by `Notify`, as today |
| A model call fails | the owner reads `Turn failed: <cause>`, the model at its next call, as today: calling the model that just failed helps nobody |
| The engine's service does not serve | the owner, from the core, as the model is what is missing |
| The reply to a stranger | log: a stranger starts no model call |
| A draft, the spinner of a press | log: nothing of the answer is lost |
| A poll that is repeated, a stream of a node that is opened again | log: the repeat is its handling, stated in its spec |
| The close of a session of an MCP server | log: nobody needs the session any more |
| The journal, the database, the start of the core | the core ends with the error |

## Fold and Wake-up (`internal/agent`)

- `state` tracks `untold int64` (seq of the latest turn with a failure after which no model call was started; 0 for none)
  and `again bool` (whether that turn had an origin starting with `failure:`).
- `state.fault(t *turn, notice said.Text)` calls `s.tell(t, notice)` and sets `s.untold, s.again = t.seq,
  strings.HasPrefix(t.origin, failureOrigin)`.
- `failed` (`send.failed` / `answer.undelivered`), `decided` (`unshown`), and `noted` (`fault.noted`) call `s.fault`.
  `unanswered` keeps `s.tell`.
- `start` clears `untold = 0` and `again = false` for `kindMessage`, `kindVersion`, `kindNotice`, and `kindApproval`
  when `t.decided != nil` (not for `kindCommand`).
- `fault.noted` (`{"action":"<what the core did>","error":"<text>"}`) folds to `[failed: <action>: "<error>"]` using
  `said.Theirs` for the error text. Exact actions:
  - `the command /<name>` (`command.go` when `Run` returns an error)
  - `the reply of the command /<name> to your owner` (`command.go` when `reply` fails)
  - `the removal of the buttons of the card of <tool>` (`approval.go` when `closeCard` fails)
  Command `Words` are never included in `fault.noted` so secrets cannot reach the model.
- In `turns.advance`, when `next()` is nil, `wakeForFailure` checks `untold != 0 && (!again || ledger.answers.Load())`.
  If true, it appends `input.received` (`kindNotice`, origin `failure:<untold>`) with the wake-up prompt and refreshes
  the ledger so the loop continues.

## Platform Recovery (`internal/channel`, `internal/channel/telegram`)

- `channel.Recovery` interface exposes `Recovered() <-chan struct{}` (buffered 1).
- `telegram.Channel.updates` records `failed = true` in `WithNotify` and sends non-blockingly to `recovered` when
  `backoff.Retry` succeeds after a failure. No extra request or polling is added (`A-18`).
- `Agent.Start` sets `ledger.answers.Store(true)` after `showMenu` succeeds. `sendFailed` and unshown `approval.decided`
  clear `ledger.answers.Store(false)`. `Agent.Run` reads `rec.Recovered()`, sets `answers.Store(true)`, and wakes the
  runner.
- **Known limit**: When only sends fail and long polling never fails, there is no recovery signal to hear; the second
  failure is told at the owner's next message.

## Fixed Reply (`internal/agent/intake.go`)

- For `stranger`, `intake.tell` only logs (`// A stranger must not be able to start a model call.`).
- For `onlyText` (owner), if `send` fails, `intake.tell` logs and appends `ledger.put` with origin
  `failure:<channel>:<message id>` and kind `notice`.

## Tool Calls (`internal/agent/calls.go`)

- `runCall` wraps tool execution: if `err != nil && ctx.Err() == nil`, logs `tool call failed` (`tool`, `error`) and
  returns `tools.Result{Content: err.Error(), IsError: true}, nil`. Cancellation errors return as-is.
- `wrapCalls` wraps the turn's `tools.Provider` (`List` errors still return as-is). `approvals.prepare` uses `runCall`.
