## Context

`internal/engine` is the port of `A-11`. Its adapters are `native` (in the core's process), `claude` and
`antigravity` (a vendor's CLI in the service `engine`), and `remote` (the port over gRPC). `process.go` of the port
package holds `Start`, `Timed` and `WritePrivate`.

## Goals / Non-Goals

Goals: one contract kept by every adapter; the port package holds interfaces, values and their constructors only;
every step written once. Non-goals: any change the owner observes on a CLI engine, a new mechanism, a new dependency.

## Decisions

**D-1. The order of a reply's parts.** `engine.Message(thought bool, reasoning, text string, toolParts ...dialog.Part)`
returns the reasoning part when the model thought, then `toolParts`, then the text part when the text is not empty.
The comment of `Reply.Message` states this order. The three adapters build their reply by it; no adapter calls
`slices.Insert` or `slices.Concat` on the parts. `Watch` still receives the message without tool parts.

**D-2. Every error of the port crosses gRPC.** `FailureKind` gains `FAILURE_KIND_TOOL_REJECTED = 8` and
`FAILURE_KIND_CLOSED = 9`; `kinds()` of `remote` names `engine.ErrToolRejected` and `engine.ErrClosed`. A test of
`remote` over `bufconn` runs over `engine.Errors()`, the list, declared in the port, of the eight errors a call of
an engine ends with, so an error added to it later without a kind fails the test. `ErrUnreachable` is not in the
list: it is the error of the client that did not reach the engine, never of a served call.

**D-3. `internal/engine/process`.** A new package that imports the standard library and `internal/engine` (for
`ErrTimeout`). It holds:
- `Timed`, moved as it is;
- `New(stdin io.WriteCloser, stdout io.ReadCloser, kill, wait func() error, log *slog.Logger) *Process`: a process
  of the streams and of the two functions, with one goroutine that calls `wait`, keeps its error and closes `Exited`;
  an exit that neither `Kill`, `Stop` nor `Close` asked for is logged as `engine exited` with the error, for every
  runtime;
- `Start(cmd *exec.Cmd, log *slog.Logger) (*Process, error)`: what `engine.Start` did, then `New` over the command's
  streams, `cmd.Process.Kill` and `cmd.Wait`;
- `Process` with `Stdin io.WriteCloser`, `Stdout io.ReadCloser`, `Exited() <-chan struct{}`, `Running() bool`,
  `Err() error` (the error of the wait, once it has exited), `Kill() error` (no error when the process has exited
  already), `Stop() error` (kill, wait for the exit, close the output) and `Close() error` (close the input and wait
  for the exit, without a kill).
The unit tests build a `Process` by `New`.
`claude` and `antigravity` keep a `*process.Process` and drop their own goroutine, channel, `running` and kill.
`engine.WritePrivate` is removed: its callers call `os.MkdirAll(dir, 0o700)` and `atomicfile.Write(path, data, 0o600)`.
The import rules: `internal/engine/process` is imported only by `internal/engine/native`, `internal/engine/claude`
and `internal/engine/antigravity`; `internal/atomicfile` is allowed to `claude` and `antigravity`.

**D-4. `PATH` from the configuration.** `engine.Config` gains `Path string`, the value of `PATH` a runtime is started
with. `RuntimeConfig.adapter` of `cmd/duq` fills it from the program's lookup of the environment. `claude` uses
`cfg.Path`; no package under `internal/engine` calls `os.Getenv`.

**D-5. The bridge's authorization.** `mcpbridge.Offer` has the field `Authorization string`, the whole value of the
header, in place of `Token`. The scheme `Bearer` is written in `mcpbridge` only.

**D-6. One text of a summary, one empty arguments.** `engine.Summary(text string) string` returns the block
`<conversation_summary>`; `native` and `transcript` call it. `tools.Arguments(raw string) json.RawMessage` returns
`{}` for a blank text and the text otherwise; `native` and `mcpbridge` call it.

**D-7. The two CLI engines.** After D-3 and D-5 each `Engine` keeps what differs between the runtimes (a session, a
digest of the tools). The implementer compares the two files: a run of three or more statements that is the same in
both moves into `mcpbridge` or `process`, whichever owns its subject; a shorter one stays.

**D-8. No silent result.** `runToolCall` of `remote` returns an error that names the tool when no provider was
offered. `native` joins the error of decoding a failed response's body to the error it returns, after the status
text.

**D-9.** `mcpbridge.Bridge.Err` becomes unexported.

## Risks / Trade-offs

The native engine's journal changes the place of the tool parts in a message → the fold and the replay read parts by
type; the unit tests of the agent and of `native` cover a step with tools.

## Migration Plan

Deployed by the pipeline. The core and the service `engine` are one image, so both sides know the two new kinds.
