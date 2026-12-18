## Why

On the production installation of `0.0.0.1` the owner sent a message, the core was restarted while the engine was
working on its turn, and the owner got `Turn failed: the core restarted.` instead of an answer. The message was in the
journal the whole time; the note of `0.0.0.1` tells the owner that a message sent while Duq restarts is still
answered, once. The project owner decided that a turn interrupted by a restart is run again after the start.

## What Changes

- A turn that was running when the core stopped is run again after the core starts: the owner gets the answer to that
  message, once. `Turn failed: the core restarted.` no longer exists.
- The turn that is run again starts a new engine session, built from the context of the journal: the runtime's old
  session may hold the interrupted message unanswered.
- A draft that showed part of the interrupted answer is replaced by the draft of the turn run again, which has the
  same identifier; nothing of the half-written answer stays beside the answer.
- The delta of `live-answer`, not yet archived, said that a restart in the middle of an answer leaves
  `Turn failed: the core restarted.`; its scenario and the sentence of its design D-7 now say that the answer arrives.
- The version is raised to `0.0.0.2`, a fix of a defect of `0.0.0.1`: the installer takes the image of the latest
  release, so the fix reaches an installation only with a release.
- Unchanged: a turn the model failed, a turn whose draft failed, a finished turn whose answer was not delivered, an
  input that was waiting behind the running turn.

## What is stored

Nothing new. The interrupted turn is the turn of the journal that has `turn.started` and no `turn.finished`; the start
of the core appends nothing for it, and the turn run again appends `model.replied`, `turn.finished` and
`answer.delivered` as any turn does. No table, column, event type or migration is added.

## What is deliberately absent

- No event that records the interruption, and no second `turn.started` of the turn.
- No limit on how many times a turn is run again, no pause before it, no message to the owner that it was
  interrupted.
- No resuming of the half-written answer: the model answers the message anew.
- No change of the turns that fail for another cause, of the order of turns, or of the delivery of a finished turn.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `telegram-text-turn`: `A core restart fails the running turn` is removed and `A core restart runs the interrupted
  turn again` is added; the scenario `Update received before a stop is answered after the start` of
  `Accepted updates are stored before they are confirmed` expects two answers and no failure.

## Impact

- `internal/agent/agent.go`: `Start` no longer finishes the started turns; it ends the engine session when one is
  open; the constant `restarted` is removed; the comments of `Start` and `step`.
- `internal/agent/agent_test.go`: the tests of D-1 and D-2.
- `internal/version/VERSION`, `internal/version/notes/0.0.0.2.md`.
- `openspec/changes/live-answer/specs/live-answer/spec.md`, `openspec/changes/live-answer/design.md`: the scenario
  `Restart in the middle of an answer` and the sentence of D-7.
- `docs/capabilities.md`: the row of `restart-resumes-turn`.
- No new dependency, process, table, variable or bus message.
