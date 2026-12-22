## Decisions

- **D-1 A reply returns nothing.** `Reply func(ctx, Reply)`. `intake.reply` logs a send that failed, as stated by
  `core-survives`; `intake.handle` returns nil after a fixed reply itself. `enginecommand.switchEngine` tells the
  switch and asks for it without a branch between the two.

- **D-2 One road to a node that is not connected.** `link.client(name)` returns
  `nodev1.NewNodeServiceClient(l.tunnels.KeyAsChannel(name))`. A call on a name with no tunnel is answered by
  `github.com/jhump/grpctunnel` with the status `Unavailable`, which `answered` already names
  `nodes.ErrNotConnected`; a call in an ended context fails, and `answered` already returns the context's error
  first. The scenarios `A name whose node went away is not connected` and the context's end of `node-link` are the
  regression tests.

- **D-3 `nodes.ErrDisconnected`.** The port declares the `*nodes.RemoteError` of the cause `node disconnected`; the
  link and the nodes in memory return it. The contract suite keeps the text, which is what the requirement states.

- **D-4 No check of what cannot be.** `cq.From.ID == 0` goes with its row of the test. `draftOf` shows what `shown`
  says is sent: `shown` answers "nothing is sent" for an answer that is white space or the marker with white space
  around it, and what it returns after a marker line is removed is never white space alone, since such an answer
  is the marker itself.

## Risks

None known: every branch removed was reached by no input the working code can be given.
