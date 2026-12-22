## Why

Two defects of the frame the adapters of a vendor's runtime share (`internal/engine/process`, `internal/engine/step`,
`internal/engine/mcpbridge`), one cause: a step that has failed is not ended where it fails.

- **A failure of the core is hidden in a tool's answer.** When `Request.Tools.Call` returns an error, which the
  tools port defines as a failure of the core, the bridge answers the runtime with an ordinary tool result holding
  the error's text, remembers the first such error, and fails the step only when the runtime has finished by
  itself (`Taken`). On Claude and Antigravity the model is given the text of an internal error, goes on, calls
  further tools, which run, and the owner watches a draft; then the whole step becomes `Turn failed`. The `native`
  adapter ends the step at the same error at once. One port, two behaviours.
- **A step that failed before its end leaves its runtime with the rest of it.** The frame stops a runtime only when
  the step failed after the time limit or the caller's context ended. A line of the Claude CLI's output that is not
  JSON fails the step in the middle of the stream; the process stays kept, and the next step in a session of the
  same kind is given to it and reads the rest of the earlier step, whose `result` line becomes the answer to the
  new message. Two adapters each stop their runtime themselves for one failure of their own (a refused token, a
  missing sign-in), which is the same rule written twice more.

## What Changes

- An error the provider returns for a tool call ends the step of a runtime at once, with that error, as on the
  `native` engine. The runtime's call is answered with an error and leaves no tool part.
- A step that fails, for any reason, stops its runtime; the next step starts another. The two stops the adapters
  made themselves go.
- The prefix the Claude CLI gives a tool's name moves from the bridge, where its comment said "a runtime", to the
  Claude adapter, its one reader; the Antigravity adapter has a form of its own.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `engine-claude`: what `Taken` returns, and what the bridge does with an error of the provider.
- `engine-isolation`: when an error of a step's tool fails the step.
- `architecture`: what the frame of the adapters of a runtime holds.

## Requirements of open changes this change builds on

`runtime-contract` and `less-code-engine`, unarchived on `master`, modify none of the three requirements; they are
taken from `openspec/specs`.

## Impact

Code: `internal/engine/mcpbridge/bridge.go` (`Offer` takes the function that fails its step; `Taken` returns the
parts; `step.failure` and `ToolPrefix` go), `internal/engine/process/kept.go` (`Run` gives the step a context an
error of a tool ends, and returns that error), `internal/engine/step/step.go` (`Timed` calls `stop` for every failed
step), `internal/engine/claude` (`toolPrefix`; the stop at a refused token goes), `internal/engine/antigravity` (the
stop at a missing sign-in goes), `internal/engine/process/processtest` (`Bridge.Call`).

Stored: nothing.

Dependencies: none added, none removed.

Deliberately absent:

- No retry of the tool call and no second attempt of the step: the error is the core's.
- No change of what a tool's own failure is: a result with `IsError` is still the model's to read, and the step
  goes on.
- No change of the `native` adapter, which already ends its step at the provider's error.
