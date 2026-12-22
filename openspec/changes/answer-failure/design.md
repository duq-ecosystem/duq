## Context

`turns.deliverAnswer` (`internal/agent/turns.go`) is the one place that reads the outcome of `Channel.Send`.
`channel.ErrRefused` appends `answer.undelivered` and closes the turn; the fold (`state.undelivered`, `events.go`)
puts `[undelivered: …]` into the context through `state.tell`, the channel's error quoted as text that is not the
core's (`said.Theirs`, `foreign-text-framed`). Any other error logs the warning `answer did not arrive`, appends nothing
and reports "did not arrive" up through `deliver` to `advance`, which returns; the turn stays the first open one,
and the next advance, at an input or a start, sends the same answer again.

## Decisions

- **D-1 One case for a failed send.** In `deliverAnswer` any error of `Send` appends `send.failed` with
  `{"error": err.Error()}`, and `refused` set when the error is `channel.ErrRefused`, and then logs the error
  `answer not delivered`. The warning `answer did not arrive` goes. `answer.undelivered` is appended nowhere; its
  type stays in `events.go`, because the fold reads the whole journal and older journals hold it. Its data is read
  as `sendFailedData`, whose `error` it has, and its handler is the one of `send.failed` with `refused` set: an
  `answer.undelivered` was written only for a message refused for good. `undeliveredData` and `state.undelivered`
  go.

- **D-2 The fold closes the turn and tells the model.** The handler of `send.failed` calls `state.tell` and marks
  the turn answered, exactly as the handler of `answer.undelivered` does; the cards of the turn's approvals are
  shown after it, as after `answer.undelivered` today. The notice, with `<k>` the turn's count of `answer.part`:

  - did not arrive: `[send failed: <k> of the messages of the answer above, or of the text sent instead of one,
    reached the owner; the next did not arrive and may or may not have been posted: "<error>"]`
  - refused: `[send failed: <k> of the messages of the answer above, or of the text sent instead of one, reached
    the owner; the platform refused the next for good: "<error>"]`

  The error is the channel's text and is given as `said.Theirs`, so it is quoted, as today. The notice is a user
  message of the turn after its assistant message, so the next model call gives it to the engine session as it
  gave the undelivered notice. `system.md` is not changed.

- **D-3 The outcome "did not arrive" leaves the application.** `deliverAnswer` and `deliver` return an error only,
  and `advance` runs until no turn is open: after `send.failed` the turn is closed. The words "the next advance, at
  the next input or the next start, sends it" go with the code under them.

- **D-4 The stop needs no case.** A send the stop cut short returns the context's error; the journal appends
  nothing in an ended context and returns that error (the contract of the port `journal`), which `deliverAnswer`
  returns before it logs; `Run` takes it for the stop (`send-outcome`, D-5). So the turn keeps `turn.finished` or
  `answer.part` as its last event, the log holds no `answer not delivered` of it, and it is sent after the start.
  It is the one send whose outcome nobody read, and its message may arrive twice, as today.

## Structure

No package, port, table, variable or library is added or changed. No timer, retry, queue, count or limit.

| Name | What changes | Decision |
|---|---|---|
| `agent.sendFailed`, `agent.sendFailedData` (`events.go`) | New: the event and its data, `error` and `refused` | D-1 |
| `agent.undeliveredData`, `state.undelivered` (`events.go`) | Go: `answer.undelivered` is read by the handler of `send.failed` | D-1 |
| the fold (`events.go`) | The handler `state.failed` of `send.failed` and of `answer.undelivered` in `turnEvents` | D-2 |
| `agent.turns.deliverAnswer` | One case for a failed send | D-1 |
| `agent.turns.deliver`, `advance` | No outcome "did not arrive" | D-3 |

Tests: unit tests of `internal/agent` with `channeltest` (`Fail`, `Messages`), `journaltest` and the engine's
double it uses today. Nothing in `test/integration` or `test/compose`.

## Risks / Trade-offs

- The owner does not get an answer whose send failed, and nothing tells the owner so; the model knows from its next
  call on.
- A message that did not arrive may be in the chat; the notice says so.
- Migration: none of the schema. A finished turn an older core left open after a send that did not arrive has no
  `send.failed` and is sent once at the first start of the new core. A rollback after a `send.failed` was written
  does not start.
