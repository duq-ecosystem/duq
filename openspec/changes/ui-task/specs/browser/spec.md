## ADDED Requirements

### Requirement: Delegated multi-step browser UI executor over CheapEngine
When `uitools.Config.CheapEngine` is configured, `internal/ui/tools` SHALL expose `ui_task` (`Consequences: false`) supporting `domain="browser"` across `target="nest"` and paired `duq-node` targets. `ui_task` SHALL drive `CheapEngine` (`A-11`, `A-22`) over `BrowserTools` in bounded chunks with a sliding `@e1..@eN` snapshot window, pin `target` on inner calls, fall back to `vision=false` on HTTP `400` image rejection, stop on `needs_owner` gates, and return a compact summary.

#### Scenario: Duq delegates a multi-step browser workflow without bloating the main conversation
- **GIVEN** Duq running with `CheapEngine` wired into `ui_task` and headless Chrome or a paired node browser available
- **WHEN** the owner asks Duq to perform a multi-page browser lookup or form workflow requiring several observations and actions
- **THEN** the primary engine invokes `ui_task(domain="browser", ...)`, `CheapEngine` executes the intermediate `browser_tabs` / `browser_snapshot` / `browser_act` steps in a sliding context window, and the primary engine receives a compact outcome (`status=completed`, `steps_used`, final `url`/`title`/`snapshot_id`, and summary) without intermediate trees or screenshots entering the main turn context

#### Scenario: Pipeline: ui_task executes multi-chunk browser workflows, pins target, and falls back to text-only on vision rejection
- **GIVEN** `UITaskTool` wired with in-memory `nest.Browser` and `nodes.Browser` behind `approval.Gate` and a scripted `CheapEngine`
- **WHEN** `ui_task` runs a 5-step browser workflow targeting a paired node (including inner tool calls that omit `target`), and when `CheapEngine` rejects a `vision=true` image request with an HTTP 400 vision error
- **THEN** `ui_task` executes with `Consequences: false`, pins every inner call to the resolved node, compacts intermediate trees across chunk boundaries into a sliding 2-snapshot window, retries seamlessly with `vision=false` after the 400 error, and returns `status=completed` with the final summary
