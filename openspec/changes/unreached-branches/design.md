## Decisions

- **D-1 A reply returns nothing.** `Reply func(ctx, Reply)`. `intake.reply` logs a send that failed, as stated by
  `core-survives`; `intake.handle` returns nil after a fixed reply itself. `enginecommand.switchEngine` tells the
  switch and asks for it without a branch between the two.

- **D-2 One road to a node that is not connected.** `link.client` no longer asks `tunnel.Ready()`. A call on a name
  with no tunnel is answered by `github.com/jhump/grpctunnel` with the status `Unavailable`, which `answered` already
  names `nodes.ErrNotConnected`. The scenario `A name whose node went away is not connected` of `node-link` is the
  regression test. The check of the context before the call stays: a call in a context that has already ended may
  still be answered, as a run of the merge group showed (`a_context_ended_before_the_call_is_its_error` of the
  contract suite returned nil), and the port states that such a call is the context's error.

- **D-3 `nodes.ErrDisconnected`.** The port declares the `*nodes.RemoteError` of the cause `node disconnected`; the
  link and the nodes in memory return it. The contract suite keeps the text, which is what the requirement states.

- **D-4 No check of what cannot be.** `cq.From.ID == 0` goes with its row of the test. `draftOf` shows what `shown`
  says is sent: `shown` answers "nothing is sent" for an answer that is white space or the marker with white space
  around it, and what it returns after a marker line is removed is never white space alone, since such an answer
  is the marker itself.

## Risks

None known: every branch removed was reached by no input the working code can be given.
