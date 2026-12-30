## MODIFIED Requirements

### Requirement: Delegated multi-step browser UI executor over CheapEngine
When `uitools.Config.CheapEngine` is set, `internal/ui/tools` SHALL expose `ui_task` (`Consequences: false`, `domain="browser"`) driving `CheapEngine` (`A-11`, `A-22`) in bounded chunks with a 2-snapshot `@e1..@eN` window and pinned `target`. `ui_task` SHALL observe typed `ui.Snapshot` and `ui.ActResult` values directly without string parsing, offer a schema-validated `ui_finish(status, summary)` tool, and fall back to `vision=false` via `errors.Is(err, engine.ErrMediaUnsupported)`.

#### Scenario: Duq delegates a multi-step browser workflow without bloating the main conversation
- **GIVEN** Duq running with `CheapEngine` wired into `ui_task` and headless Chrome or a paired node browser available
- **WHEN** the owner asks Duq to perform a multi-page browser lookup or form workflow requiring several observations and actions
- **THEN** the primary engine invokes `ui_task(domain="browser", ...)`, `CheapEngine` executes intermediate `browser_*` steps and calls `ui_finish`, and the primary engine receives a compact outcome (`status=completed`, `steps_used`, final `url`/`title`/`snapshot_id`, and summary) without intermediate trees or screenshots entering the main turn context

#### Scenario: Pipeline: ui_task executes multi-chunk browser workflows, pins target, and falls back to text-only on vision rejection
- **GIVEN** `UITaskTool` wired with in-memory `nest.Browser` and `nodes.Browser` behind `approval.Gate` and a scripted `CheapEngine`
- **WHEN** `ui_task` runs a 5-step browser workflow targeting a paired node (including inner tool calls that omit `target`), `CheapEngine` rejects a `vision=true` image request with `engine.ErrMediaUnsupported`, and finishes via `ui_finish(status="completed", ...)`
- **THEN** `ui_task` executes with `Consequences: false`, pins every inner call to the resolved node, compacts intermediate trees into a sliding 2-snapshot window, retries seamlessly with `vision=false` on `engine.ErrMediaUnsupported`, and returns `status=completed` with typed snapshot metadata and summary
