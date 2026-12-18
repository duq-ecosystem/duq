## Context

`Agent.Start` (`internal/agent/agent.go`) reads the journal and appends `turn.finished` with the error
`the core restarted.` for every turn that has `turn.started` and no `turn.finished`; `deliver` then sends
`Turn failed: the core restarted.`. `step` already runs a turn whether or not it has `turn.started`: it appends
`turn.started` only when the turn has none. `state.finish` ends the engine session of a failed turn, because the
runtime's session may hold the turn's message unanswered.

## Goals / Non-Goals

**Goals:** the interrupted turn is answered after the start, once, with less code than today.

**Non-Goals:** resuming a half-written answer; recording the interruption; limiting repeats.

## Decisions

### D-1. The start leaves the interrupted turn open

The loop of `Start` that finishes the started turns and the constant `restarted` are removed, with the second
`refresh` that read what the loop appended. The turn stays in `state.open` as started and not finished; `advance`
gives it to `step`, which skips `turn.started` and calls the engine with the context of the journal, where the turn's
message already is (`state.context` holds the message of every started turn). The turn then ends as any turn.

Alternative not taken: a new event `turn.interrupted` and a second `turn.started`. Nothing reads such a fact, and the
journal would hold two starts of one turn.

### D-2. The turn run again starts a new engine session

After the first `refresh`, when an open turn is started and not finished, `Start` sets `state.session` to the empty
string. The call of `step` then carries no session, and the adapter builds one from the context, as it does after a
failed turn (`state.finish`). The `model.replied` of the turn stores the new session. Nothing is appended for this: a
core that stops again before the reply finds the same turn and clears the session again.

Alternative not taken: keeping the session. The runtime may have stored the interrupted message in it, and the model
would see the message twice.

### D-3. The draft

The draft of a turn has the turn's seq as its identifier (`startDrafter(..., t.seq)`), so the draft of the turn run
again takes the place of a draft the stopped core left; the final message removes it as today. No code changes.

### D-4. The version

`internal/version/VERSION` holds `0.0.0.2`; `internal/version/notes/0.0.0.2.md` holds one line: a message Duq was
answering when it restarted is answered after it starts. The job `release` publishes it with `latest`.

## Risks / Trade-offs

- A turn whose call makes the core stop every time is run again at every start → the core's restart policy and the
  owner see it in the log; a limit of repeats is deliberately absent.
- The model is called twice for one message when a restart interrupts it → the cost of one call; the owner asked for
  the answer.

## Migration Plan

None: a journal of `0.0.0.1` holds finished turns only, since its start finished every interrupted one.
