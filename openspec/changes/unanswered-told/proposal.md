## Why

A refactoring: nothing the owner observes changes. The core told the model of what became of an approval in two
ways. The fold of `approval.decided` has one `switch` of the statuses, and two of them are the core's word to the
model that an action did not run:

- `unshown` (the card could not be shown) is told by `state.tell`: a user message of the core's own, put into the
  context where the fold stands. A failed send and a failed turn are told the same way.
- `unanswered` (the owner wrote without answering the card) was kept on the turn, `turn.unanswered`, and written
  later by `messageSeen` as lines in front of the owner's text, inside the owner's message.

The second way needed a field of the turn that lived from the fold of the decision to the fold of `turn.started`,
a loop of its own, and a third condition in `messageSeen`; and it put the core's words into the message of the
owner.

## What Changes

- The fold of `approval.decided` with the status `unanswered` tells the model by `state.tell`, as it tells an
  `unshown` one. The line is the same, letter for letter. It is a user message of its own that stands before the
  owner's message, since the approvals are closed before the turn of that message starts.
- `messageSeen` writes the marks of the message alone: of its command and of a notice.
- Deleted: the field `turn.unanswered`, and the loop and the condition of `messageSeen` that read it.

What the model is given holds the same texts in the same order; the line of an unanswered approval and the owner's
text are two user messages where they were one. An adapter of a vendor's CLI gives the messages after the last
assistant one joined by a blank line, the native adapter gives each as a message of the user.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `owner-approval`: the requirement `The owner's next message closes the open approvals as unanswered` says that
  the line of a closed approval is a user message before the owner's message, not the beginning of it.

## Impact

- Code: `internal/agent/events.go`, `internal/agent/context.go`.
- Stored: nothing changes. The journal holds the same `approval.decided` with the status `unanswered`; the line the
  model is given is, as before, written from it when the journal is read and is kept nowhere.
- No dependency, process, table or mechanism is added.

## Deliberately absent

- The marks of a command and of a notice stay lines in front of the message's text: they say what the message
  itself is, and the requirements `The model sees the command's mark` (`start-signal`) and `The model is told what
  a notice is` (`input-types`) state that form.
- The system text is not changed: it tells the model of a message preceded by `[unanswered approval for ...]`, and
  the owner's message still is.
- Nothing rewrites the journal: a turn of an older journal is told by the same fold.
