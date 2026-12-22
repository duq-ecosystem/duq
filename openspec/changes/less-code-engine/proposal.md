## Why

A review of the structure and the size of the engine packages (`internal/engine/**`) found no dead code and no unused
name, and a short list of what the code holds beyond what it needs: functions with one caller that only forward, a
splitter of lines and a template the standard library gives in one call, switches of three cases that have two
outcomes, and columns of a test table that repeat another column. The owner's order is that the code becomes smaller
with its behaviour as the specs state it.

## What Changes

- `internal/engine/process`: `Start` splits the runtime's standard error into lines by `bufio.Reader`; the type
  `lines` is gone.
- `internal/engine/antigravity`: the agent file is written by `fmt.Sprintf` of a constant format; the parsed
  `text/template`, its function `json` and `agentFile` are gone. `Engine.step` is the closure `Step` gives `Run`.
  `SignedIn` is one comparison.
- `internal/engine/claude`: `Engine.step` is the closure `timed` gives `Run`; `Engine.kill` is the function `call`
  gives `context.AfterFunc`; `outputLine.outcome` is part of `Engine.result`.
- `internal/engine/remote`: `handleToolCall` and `runToolCall` are one function; `fromUsage` is part of `fromReply`.
- `internal/engine/native`: `SignedIn` is one comparison; `listTools` has no branch for an empty list.
- `internal/engine/enginetest`: `CredentialsContract` takes the keeper it checks and runs its steps as one sequence;
  the table of `Contract` has no column for the usage and none for the watched text, which the last model call and
  the reply's message give.

No behaviour a user observes changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: the engine packages write nothing the standard library gives, and the contract of a keeper of a
  sign-in is one sequence.

## Impact

Code: `internal/engine/{process,antigravity,claude,remote,native,enginetest}`, and the three tests that call
`CredentialsContract` (`internal/credentials/file`, `internal/credentials/store`, `internal/engine/enginetest`).
Stored: nothing. Dependencies: none.

Deliberately absent:

- Everything in `internal/engine/mcpbridge`, `processtest.Bridge` and the constructors that take an
  `http.RoundTripper` or a listener: pull request 199 rewrites them.
- The compile-time assertions `var _ Port = (*T)(nil)`: they name the port in the adapter's own package.
- `antigravity.sessionMeta` as a literal: it would build JSON by hand in place of `acp.Meta.Set`.
- The tests that repeat a row of a table beside them (`step_test.go`, `claude/signin_test.go`): each carries the
  title of a scenario.
