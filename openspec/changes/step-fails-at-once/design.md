## Context

`process.Kept.Run` runs a step of a vendor's runtime: `step.Timed` bounds it, `mcpbridge.Bridge.Offer` begins the
bridge's step with the request's tools, the adapter's `run` talks to the runtime, `Bridge.Taken` ends the bridge's
step.

The bridge's handler of a tool (`Bridge.call`) has no way to end the step it serves: it runs in a request of the
runtime, apart from `run`. So an error of `provider.Call` was written into the tool's answer and kept in
`step.failure` for `Taken`, and `Run` joined it to the step's outcome afterwards.

`step.Timed` called `stop`, which for `Kept` is `Kept.Stop`, only when the step failed after its time limit or the
caller's context had ended. `claude.Engine.result` and `antigravity.Engine.Step` each called `Stop` themselves for one
more failure. Any other failure left the runtime kept: `claude.cli.next` returns an error for a line that is not
JSON while the CLI is still writing the step.

## Structure

No package, port, table, variable or library is added.

| Name | What changes | Decision |
|---|---|---|
| `mcpbridge.Bridge.Offer` | Takes `fail func(error)`, kept with the step | D-1 |
| `mcpbridge.Bridge.call` | An error of the provider: `fail` of the step it began in, and the error to the runtime; of an ended step, the log line as before | D-1 |
| `mcpbridge.Bridge.Taken` | Returns the parts; `step.failure` goes | D-1 |
| `process.Kept.Run` | Runs `run` in a context with a cause, whose cancel it gives to `Offer`; returns the cause when a tool ended the step | D-1 |
| `step.Timed` | Calls `stop` for every failed step | D-2 |
| `claude.Engine.result`, `antigravity.Engine.Step` | Return their error without `Stop` | D-2 |
| `mcpbridge.ToolPrefix` | Goes; `toolPrefix` of `internal/engine/claude` | D-3 |
| `processtest.Bridge.Call` | New: one call of a tool as a runtime, for the test of the frame, which may not import the MCP SDK | D-1 |

`internal/engine/process` and `internal/engine/step` import nothing new.

## Decisions

- **D-1 The bridge fails its step through a function of the step.** `Run` makes `running, fail :=
  context.WithCancelCause(ctx)` of the step's bounded context, gives `fail` to `Offer` and `running` to `run`. The
  handler calls `fail(err)` for an error of the provider and returns the error, which the MCP SDK answers as an
  error of the call. Both adapters already end `run` when its context ends: the Claude adapter kills the CLI
  (`context.AfterFunc`), the Antigravity adapter's prompt returns. After `run`, a cause of `running` while the
  bounded context still lives is the tool's error, and is the step's; a bounded context that ended is the time
  limit or the caller, as before. A call whose step has ended has nothing to fail: its error is logged, as stated.

  *Rejected:* a channel of failures the frame selects on: `run` is one blocking call of the adapter, and a context
  is what already ends it. *Rejected:* keeping the tool answer with the error's text beside the cancel: the runtime
  is being stopped, and the text of an internal error is not the model's.

- **D-2 Every failed step stops its runtime.** `Timed` calls `stop` whenever the step returns an error, and joins
  its error; the time limit and the caller's end only choose which error the step is. A runtime is therefore kept
  only after a step it finished. The lost session of the Claude CLI and of the Antigravity CLI is replaced inside
  `run`, before the step fails, and is not touched. The application ends the engine session after a failed turn,
  so a runtime kept after one would be replaced by the next step in most cases already.

  *Rejected:* stopping the Claude CLI in `cli.next` at a line that is not JSON: one more failure with a stop of its
  own, the third; the rule belongs to the frame.

- **D-3 The Claude CLI's prefix is the Claude adapter's.** `mcp__<server>__` is how the Claude CLI names a tool of
  an MCP server; `internal/engine/claude/process.go` holds it, built from `mcpbridge.ServerName`.

## Risks

- A step that fails for a reason that left the runtime sound, the provider's limit for one, now starts the runtime
  again at the next step: one start of a process after a failed turn.
- The Antigravity CLI is sent `session/cancel` when a tool's error ends the step, and is then stopped.
