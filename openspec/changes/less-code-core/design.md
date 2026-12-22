## Structure

No package, port, table, variable or library is added or removed; no import rule changes. Finding by finding:

- **`agent.Run`** gives each channel's `Receive` the callback that calls `intake.accept`; `intake.receive` did only
  that.
- **`intake.reply`** chooses how a reply of the core is sent (choices as buttons, the text alone, the text with its
  plain line), sends it, and logs a reply that cannot be sent; it returns nil as before.
- **`discovery.found`** has the unexported field `score`, which `encoding/json` does not write. The matches are a
  list of `found`, sorted stably by the score, and the first `Search` of them are marshalled; the list starts empty
  and not nil, so that no match is written as `[]`, as before.
- **`version.Since`** keeps the note of the current version when it parses it, and filters the notes with
  `slices.DeleteFunc`. The errors and their order are as before: a version of a wrong form, then a current version
  without a note, then a last version of a wrong form.
- **`telegram.SendApproval`** writes the callback data of its two buttons as `approvalPrefix + id + ":" + choice`.
- **`provision.KeepCredential`** returns `errors.New("the credential is empty")`.
- **`nodestest.Contract`**: `all(ctx, t, n, alpha, want)` asks both requests and reports one whose error is not
  `want`; `waiting(ctx, t, open, alpha)` connects a node that waits, starts both requests, waits until both wait on
  the node, and returns what takes the node away and the answers. The names of the subtests and what each asserts
  are as before.
- **`channeltest.Channel`**: `New` makes the maps of `Pair` and `Messages`; `Send` records the part it is given.
- **`identitytest.Identity.Owner`** reports no owner while no account is kept: `PairOwner` always keeps one.
- **`column[T]`** of `test/integration/migrations_test.go` runs a query and collects its one column.

## Decisions

- **D-1** No behaviour changes, so no test of new behaviour is written; the tests that exist cover every changed
  part and were green before and after.
- **D-2** The refusal of a part outside the text leaves the double because no test of a consumer reaches it: the
  application asks for the next part only while `Send` reports a later one. The port's rule stays tested where it
  is implemented, on the Telegram adapter.
