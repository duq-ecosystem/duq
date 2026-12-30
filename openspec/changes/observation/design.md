# Design: observation

## Architecture & Mechanisms

1. **Event-driven rolling-window exponential failure observer (`internal/telemetry`, `A-18`, `A-19`)**:
   - Constants: `DefaultFailureWarnWindow = 15 * time.Minute` and `DefaultToolFailureThreshold int64 = 3`, configurable on `telemetry.Config` via `FailureWarnWindow`, `ToolFailureThreshold`, and `OnFailureAlert FailureAlertFunc` (or dynamically via `Collector.SetFailureAlert`).
   - Value and callback:
     - `FailureAlert`: `Category`, `Subject`, `Count`, `Threshold`, `Multiplier`, `WindowSeconds`, `LastError`.
     - `FailureAlertFunc`: `func(ctx context.Context, alert FailureAlert)`.
     - `FailureAlert.FormatNotice()`: single-line `[observation: <category>/<subject>] <count> operational failure(s) (<mult>x threshold <threshold>) in <window>s; latest error: "<escaped-bounded-error>".` (quoting external error text on one line per `persona` `# Protocol`, bounded to 240 valid UTF-8 bytes).
   - Rolling-window exponential milestones per `(category, subject)` bucket:
     - Each bucket tracks `windowStart`, `count`, and `nextMult` (`1, 2, 4, 8...`). When `count == 0` or `now.Sub(windowStart) >= window`, the bucket resets (`windowStart = now`, `count = 0`, `nextMult = 1`).
     - Threshold `1` (`1, 2, 4...` failures in window):
       - `RecordNodeError` (`ctx.Err() == nil`): `category = "node"`, `subject = <node>`.
       - `WrapSpeech` (`err != nil && ctx.Err() == nil`): `category = "speech"`, `subject = <op>`.
       - `RecordTriggerFire` (`err != nil && ctx.Err() == nil`): `category = "trigger"`, `subject = <name-or-id>`.
       - `WrapEngine` (`err != nil && ctx.Err() == nil && level != "default"`): `category = "engine"`, `subject = <engine>/<level>`.
     - Threshold `ToolFailureThreshold` (`DefaultToolFailureThreshold = 3`, so `3, 6, 12...` failures in window):
       - `WrapSource` (`isOpErr && ctx.Err() == nil`): `category = "tool"`, `subject = <tool-name>`, filtering isolated bad-argument tool calls while reporting broken tools or disconnected MCP servers.
   - OpenTelemetry instrumentation: increments counter `duq.failure_alerts` (`duq.failure.category`, `duq.failure.subject`) and stamps `duq.failure_alert.multiplier` on the active error span before `span.End()`.

2. **Cancellation and self-loop suppression (`internal/telemetry/wrap.go`)**:
   - Canceled contexts (`ctx.Err() != nil`) never feed the failure observer.
   - In `WrapEngine.Step(ctx, req)`, when `ctx` already carries the unexported `observationSuppressedKey{}` context marker or `req` is servicing an `[observation: ...]` core notice turn (detected from the current turn's user message lines: optional `[owner language: ...]` and `[notice]` core headers followed by `[observation: `, rejecting `[channel: ...]` user chat messages so owner text cannot spoof suppression and completed/failed prior turns do not carry suppression into later turns), `Step` marks `ctx` with `observationSuppressedKey{}` before `tracer.Start(ctx, ...)`.
   - Every child call running under `spanCtx` (core/MCP tools via `WrapSource` directly or through `remote.Client`, speech tools via `WrapSpeech`, and nested `cheap`/`strong` `WrapEngine` steps such as `ui_task`) inherits `observationSuppressedKey{}` and suppresses `FailureAlert` emission, breaking any self-triggering notification loop.

3. **Persona protocol and composition-root wiring (`internal/persona`, `cmd/duq`, `docs/capabilities.md`)**:
   - `internal/persona/agent.md` adds `- \`[observation: ...]\`: ...` under `# Protocol` within `persona.MaxAgentBytes = 3600`, instructing Duq to check read-only `telemetry` if needed and tell the owner briefly in plain words what broke and what matters, or output `NO_REPLY` when the event is transient noise or already reported.
   - `cmd/duq/core.go` registers `s.telemetry.SetFailureAlert(s.notifyFailureAlert)` alongside `SetTokenAlert` in `server.run`; `notifyFailureAlert` logs via `s.log.WarnContext` and calls `s.agent.Notify(ctx, alert.FormatNotice())` (logging and ignoring `Notify` errors before start/shutdown just like `notifyTokenAlert`).
   - `docs/capabilities.md` marks `observation` as `done`.
