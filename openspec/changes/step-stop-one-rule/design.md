## Context

`Engine.Step` is implemented by the three adapters and by the remote client. The adapters bound a step with
`step.Timed`; the adapters of a vendor's runtime run it inside `process.Kept.Run`, which offers the step's tools
through `mcpbridge.Bridge`.

## Structure

No package, port, table, variable or library is added.

| Name | What changes | Decision |
|---|---|---|
| `engine.Stopped` | New, in the port: the error of a step that failed, the context's when the context has ended | D-1 |
| `Engine.Step` | Its comment states what a stopped step returns | D-1 |
| `step.Timed` | Calls `engine.Stopped` for the step that outlasted its bound | D-1 |
| `remote.Client.Step` | Runs the step in `run` and calls `engine.Stopped` once for its failure; `sendRequest` and `receiveRun` read no context | D-2 |
| `mcpbridge.Bridge` | `Offer` takes `stop func()`; the step keeps `failed`; `Taken` returns the parts and the failure | D-3 |
| `process.Kept.Run` | Reads the failure from `Taken`; its context is cancelled without a cause | D-3 |

## Decisions

- **D-1 The rule lives in the port.** The port is what both the adapters and the remote client implement, and the
  rule is part of what `Step` returns, so `internal/engine` holds it beside the named errors.

  *Rejected:* the function in `internal/engine/step`. The remote client is no adapter and may not import it (`A-3`).

- **D-2 The client applies the rule to the whole step.** A step through the client that fails once the caller's
  context has ended returns the context's error whatever failed, an error of the stream, of a tool or of the served
  engine, as a step bounded by `Timed` does.

- **D-3 The bridge keeps the failure of its step.** The bridge is where the provider's error appears and it already
  guards the step with its mutex, so the error is a field of the step, joined when more than one call fails, and
  `Taken`, which ends the step, hands it over. The step's context is only what stops the runtime.

  *Rejected:* the provider's error as the cause of the step's context. The cause of a derived context is also its
  parent's, so the reader had to ask the parent whether it had ended to know whose error it held.
