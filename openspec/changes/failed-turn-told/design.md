## Decisions

- **D-1** `state.finish` puts the note of a started turn that failed into the context by `state.tell`, the one way
  the core's words reach the model (`answer.undelivered` uses it), in place of the assistant's message. The note is
  built from the turn's failure and from `turn.text`, the one source of what the owner is sent.
- **D-2** The note says three things the assistant's message did not: the turn failed before it produced an answer,
  and why; the core sends the owner the text instead of an answer, so no answer is undelivered; no answer is owed
  for the turn's message, which is what the assistant's message stood for (`so that the model does not answer its
  message in a later turn`).
- **D-4** The note says `before it produced an answer`, and not `and no answer` beside what the owner was sent, which
  reads as an answer that existed and was not sent. It does not say that no text was written: a call that fails after
  the model wrote text (the time limit, the length limit, a draft that could not be shown) leaves that text nowhere,
  neither in the journal nor in the context, and the turn has no answer all the same. An answer that could not be
  sent never reaches this note: its turn finished without an error, and it is told by `answer.undelivered`.
- **D-5** The note is folded at `turn.finished`, before the text is sent, so it says what the core does, `The core
  sends the owner`, and not what the owner received: the send of that text may fail, and then `answer.undelivered`
  follows the note. Its text names both things a turn sends, `the answer above, or … the text sent instead of
  one`, in the words of the note of a failed turn, so the two notes of one turn agree: the core sends the text; none
  of its messages reached the owner. Wording only: no event, no branch, nothing stored.
- **D-3** The note stands after the turn's user message, as two user messages in a row, the form the context has
  already after an answer that could not be sent; the adapters and `internal/engine/transcript` take it as it is.

## Structure

One function of `internal/agent/events.go` changes, and the text of the note of `state.undelivered`. No package,
port, event, dependency or stored value is added.

## Alternatives

- **Keep the assistant's message and reword it.** Refused: whatever stands there is read by the model as its own
  words; the confusion is the role.
- **A line of the system prompt that explains `Turn failed`.** Refused: it would explain a misleading entry instead
  of removing it.
