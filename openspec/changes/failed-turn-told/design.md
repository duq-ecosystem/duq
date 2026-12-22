## Decisions

- **D-1** `state.finish` puts the note of a started turn that failed into the context by `state.tell`, the one way
  the core's words reach the model (`answer.undelivered` uses it), in place of the assistant's message. The note is
  built from the turn's failure and from `turn.text`, the one source of what the owner is sent.
- **D-2** The note says three things the assistant's message did not: the turn failed and why; the owner was sent
  the text, so nothing is undelivered; the turn's message got no answer and none is owed, which is what the
  assistant's message stood for (`so that the model does not answer its message in a later turn`).
- **D-3** The note stands after the turn's user message, as two user messages in a row, the form the context has
  already after an answer that could not be sent; the adapters and `internal/engine/transcript` take it as it is.

## Structure

One function of `internal/agent/events.go` changes. No package, port, event, dependency or stored value is added.

## Alternatives

- **Keep the assistant's message and reword it.** Refused: whatever stands there is read by the model as its own
  words; the confusion is the role.
- **A line of the system prompt that explains `Turn failed`.** Refused: it would explain a misleading entry instead
  of removing it.
