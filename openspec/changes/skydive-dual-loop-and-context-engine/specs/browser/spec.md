## REMOVED Requirements

### Requirement: Delegated multi-step browser UI executor over CheapEngine
**Reason**: Replaced homemade multi-chunk re-prompting and `ui_finish` pseudo-tool with pre-seeded single-step native MCP execution over `CheapEngine`.
**Migration**: Call `ui_task(domain="browser"|"screen"|"all", keep_opened_tabs=...)`, which prefetches the initial frame in Go and runs one native `CheapEngine.Step`.

## ADDED Requirements

### Requirement: Pre-seeded native MCP browser UI executor over CheapEngine
When `uitools.Config.CheapEngine` is set, `internal/ui/tools` SHALL expose `ui_task` (`Consequences: false`, `domain="browser"|"screen"|"all"`, optional `keep_opened_tabs`) running one native `CheapEngine.Step` (`A-11`, `A-22`) over a uniform pinned tool schema, concurrently prefetching (`sync.WaitGroup`) the initial frame (`vision=false`), auto-closing task-opened tabs unless `keep_opened_tabs=true`, and retrying once with `vision=false` on `engine.ErrMediaUnsupported`.

#### Scenario: Duq executes a pre-seeded multi-step browser workflow without bloating the main conversation
- **GIVEN** Duq running with `CheapEngine` wired into `ui_task` and headless Chrome or a paired node browser available
- **WHEN** the owner asks Duq to perform a multi-page browser lookup or form workflow requiring several observations and actions
- **THEN** `ui_task(domain="browser", ...)` prefetches the initial browser tab state in Go, executes intermediate `browser_*` steps in one native `CheapEngine.Step`, auto-closes temporary task-opened tabs on completion, and returns a compact outcome (`status=completed`, `steps_used`, final `url`/`title`/`snapshot_id`, and summary) without intermediate trees or screenshots entering the main turn context

#### Scenario: Pipeline: ui_task executes pre-seeded single-step browser workflows, pins target, and falls back to text-only on vision rejection
- **GIVEN** `UITaskTool` wired with in-memory `nest.Browser` and `nodes.Browser` behind `approval.Gate` and a scripted `CheapEngine`
- **WHEN** `ui_task` runs a browser workflow targeting a paired node (including inner tool calls that omit `target`), `CheapEngine` rejects a `vision=true` image request with `engine.ErrMediaUnsupported`, and completes with temporary opened tabs
- **THEN** `ui_task` executes with `Consequences: false`, injects the pre-seeded initial tab/snapshot state into the first `CheapEngine.Step` prompt, pins every inner call to the resolved node, retries seamlessly with `vision=false` on `engine.ErrMediaUnsupported`, auto-closes task-opened tabs unless `keep_opened_tabs=true`, and returns `status=completed` with typed snapshot metadata and summary
