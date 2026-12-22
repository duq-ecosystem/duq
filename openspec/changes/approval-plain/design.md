## Structure

No package, table, variable or library is added or removed; no import rule changes.

- **`internal/approval`**. `Gate.ForTurn(record func(Pending)) tools.Provider` returns the view of a step; a call of
  a tool with consequences, its arguments compacted and its card resolved as before, is given to `record` as
  `Pending{Tool, Description, Arguments}`. `ExecuteApproved` is unchanged; it never read the identifier.
- **`internal/agent`**. `turns.answer` keeps `var pending []approval.Pending` and gives the gate a function that
  appends to it, exactly as `turnRecorder.Record` appended to its list. When the model has
  replied, `approvals.requestEvents(seq, pending)` writes one `approval.requested` for each, with the identifier
  `fmt.Sprintf("%d-%d", seq, i+1)`: the same text `ids(seq)` produced call by call, since the gate recorded in the
  order of the calls.

## Decisions

- **D-1** The identifiers do not change, and the test `Pipeline: The approvals of a step are named by the turn and
  their order` (`internal/agent`), which reads them from the journal, stays as it is and proves it.
- **D-2** The row `a_tool_with_consequences_never_bypasses_the_gate` of the gate's table and the separate test of
  `Pipeline: A call with consequences is recorded frozen and its provider is not called` were one case. The row
  takes the scenario's arguments, `{ "path" : "old.md" }`, and its title; the other scenario's title stays beside it
  as a comment.
