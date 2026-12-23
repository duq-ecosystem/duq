## Structure

No package, port, table, variable or library is added.

| Name | What changes | Decision |
|---|---|---|
| `approval.Gate.passing` | New, not exported: the provider's tools, each with the call that passes the gate, given the decision of a call with consequences | D-1 |
| `approval.call` | Takes the decision in place of the recorder | D-1 |
| `approval.Gate.ForTurn` | `passing` with the decision that records the call as pending (`requestApproval`) | D-1 |
| `approval.Gate.ExecuteApproved` | `passing` with the decision that runs the tool, called by the name and the frozen arguments | D-1 |

## Decisions

- **D-1 One path in the gate, one value that differs.** A call of a tool is: the name becomes a tool of the
  provider's list (`tools.ProviderFunc.Call`), the arguments are compacted, a tool without consequences runs, and
  a tool with consequences is given to the decision. The model's step and the owner's approval are two decisions
  of that last step and nothing else.

- **D-2 The engine port is not changed.** *Rejected:* a step of the engine that is suspended at a call with
  consequences and continues when the owner presses. An approval never expires and outlives a restart, so the
  suspended step would be state of the conversation kept in the memory of the core and of a vendor's runtime
  (`A-6`, `A-11`: every call carries the whole context, and the journal is the one place of the conversation).
  *Rejected:* a field of `engine.Request` that makes the adapter run the approved call before the model is asked:
  a vendor's runtime cannot be made to call a tool, so each adapter would call the provider itself and tell the
  model in text, which is what the application does once, for every engine, with the journal's `tool.started` and
  `tool.executed` around the call. The application stays the one caller of an approved call; the gate is the one
  path of the call itself.
