## Structure

No package, port, table, variable or library is added.

| Name | What changes | Decision |
|---|---|---|
| `turns.command` (`internal/agent/command.go`) | Logs the failure of a command or of its reply, and tells the failure of a command, only while the runner's context lives | D-1 |
| `reply` (`internal/agent/command.go`) | Returns the error of the send and logs nothing | D-2 |
| `notSent` (`internal/agent/command.go`) | New, not exported: the one place that logs `reply not sent` | D-2 |
| `intake.tell` (`internal/agent/intake.go`) | New, not exported: sends the stranger's or the fixed reply and logs its failure, whatever the cause | D-2 |
| `approvals.decide` (`internal/agent/approval.go`) | Logs a failed removal of a card's buttons only while the runner's context lives | D-1 |

## Decisions

- **D-1 The runner's context tells the stop.** The context `turns.command` is given ends at the core's stop, and in
  an ended context the journal appends nothing, so the turn stays open and the next core runs the command again. So
  a failure is an outcome only while that context lives. It is the context of the runner that is read, not the one
  the command replies in: a command may reply in a context of its own, whose end is no stop of the core.
  `approvals.decide` runs in the same context, and its `approval.decided` is appended after the removal by the same
  journal: what holds for a command holds for a card.

  *Rejected:* `errors.Is(err, context.Canceled)`: a command may return that error of a context of its own while the
  core lives, and a send cut short may return another error.

  *Rejected:* logging after the turn's end is appended, as for an answer: a reply that failed while the core ran
  would be missing from the log when the core stops before the command returns, as a switch of the engine stops it.

- **D-2 The caller of a send decides what its failure is.** The stranger's and the fixed reply are not in the
  journal and no core sends them again, so `intake.tell` logs every failure of theirs. A command's reply is logged
  by D-1.
