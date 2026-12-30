# browser Specification

## Purpose

Allows Duq to operate headless and live web browsers symmetrically across the server (`duq nest`) and paired client devices (`duq-node`) behind library-agnostic UI ports, combining compressed accessibility-tree snapshots (`@e1..@eN`), on-demand Set-of-Marks visual frames, and fast local action batching without vendor lock-in.

## Requirements

### Requirement: Symmetrical browser tabs, snapshots, and batched actions across nest and nodes
`proto/duq/ui/v1/ui.proto`, `NodeService`, and `NestService` SHALL define `BrowserTabs`, `BrowserSnapshot`, and `BrowserAct` behind 3-method `nodes.Browser` and `nest.Browser` ports (`A-4`) over `internal/ui`. Only `pkg/node/local` and `internal/nest/host` (`A-3`) SHALL import `github.com/duq-ecosystem/cua/browser`, enabling a `Duq` presence frame on headed node browsers and returning `@e1..@eN` snapshots, optional Set-of-Marks JPEGs, and `wait_settle` (`A-18`).

#### Scenario: Duq navigates and extracts information in the server headless browser
- **GIVEN** the production installation with `duq nest` running and Chromium available on the server host
- **WHEN** the owner asks Duq to open a web page on the server, inspect its interactive elements, and perform a multi-step navigation or form lookup
- **THEN** Duq invokes `browser_tabs`, `browser_snapshot`, and `browser_act` with `target="nest"` without approval cards, receives `@e1..@eN` accessibility snapshots (and a Set-of-Marks image when `vision=true`), and answers with the page result

#### Scenario: Duq operates a browser on a paired client node
- **GIVEN** a paired online `duq-node` device (`laptop` or `pc`) with a local Chrome or Edge browser (managed profile or live attached session via `DevToolsActivePort` / CDP endpoint)
- **WHEN** the owner asks Duq to open or inspect a tab on that device and execute a batched interaction (`click`, `fill`, `type`, `press`, `select`, `hover`, `scroll`, `navigate`, `eval_js`, `wait_settle`)
- **THEN** Duq invokes `browser_tabs` / `browser_act` targeting that node over its reverse tunnel, marks the operated tab with the `Duq` presence frame, and receives the updated post-action `@e1..@eN` snapshot in one round-trip

#### Scenario: Pipeline: Browser RPCs round-trip over node and nest reverse tunnels and enforce library isolation
- **WHEN** `nodes/link.Link` and `nest/link.Link` call `BrowserTabs`, `BrowserSnapshot` (with and without `vision=true`), and `BrowserAct` over `bufconn`, and `golangci-lint run` checks `depguard` boundaries
- **THEN** both tunnels round-trip tab metadata, `@e1..@eN` elements, Set-of-Marks JPEG bytes, batch outcomes, and updated snapshots, map unconfigured runners or disconnected peers to `codes.FailedPrecondition` or `ErrNotConnected`, and `depguard` refuses any import of `github.com/duq-ecosystem/cua` outside `pkg/node/local` and `internal/nest/host`

#### Scenario: Pipeline: Headed node browser configures Duq presence overlay while headless browser leaves presence unset
- **GIVEN** `pkg/node/local` resolving `browser.Config` for headed managed, attached, and headless managed node sessions
- **WHEN** `resolveBrowserConfig` builds the `cua/browser` configuration
- **THEN** headed managed and attached configurations set `PresenceLabel="Duq"` and `PresenceColor="#F59E0B"`, whereas headless configurations leave `PresenceLabel` empty

### Requirement: Built-in browser tools with unified target routing and zero censorship
`internal/ui/tools` SHALL expose `browser_tabs`, `browser_snapshot`, and `browser_act` with `Consequences: false` (`A-12`), routing `target="nest"` (default when omitted) to `nest.Browser` and paired node slugs or UUIDs to `nodes.Browser`. When `vision=true`, `tools.Result.Blobs` SHALL carry the Set-of-Marks JPEG frame alongside the `@e1..@eN` text. No URL allowlist, domain blocklist, or content guard SHALL restrict navigation.

#### Scenario: Pipeline: Built-in browser tools route between nest and paired nodes and attach vision blobs
- **GIVEN** `uitools` wired with in-memory `nest.Browser` and `nodes.Browser` behind `approval.Gate`
- **WHEN** `browser_tabs`, `browser_snapshot` (`vision=true`), and `browser_act` are invoked for `"nest"` and for a paired node slug/UUID
- **THEN** all three tools execute with `Consequences: false` without recording pending approvals, route accurately to `nest` or the resolved node, return `@e1..@eN` text plus JPEG `tools.Blob` in `Result.Blobs` when `vision=true`, and return `IsError: true` on invalid arguments or offline targets

### Requirement: Delegated multi-step browser UI executor over CheapEngine
When `uitools.Config.CheapEngine` is set, `internal/ui/tools` SHALL expose `ui_task` (`Consequences: false`, `domain="browser"|"screen"|"all"`) driving `CheapEngine` (`A-11`, `A-22`) in continuous chunks (12 calls per chunk default) with a 2-snapshot `@e1..@eN` window and pinned `target`, observing typed `ui.Snapshot`/`ui.ActResult` values, offering `ui_finish`, and falling back to `vision=false` on `engine.ErrMediaUnsupported`.

#### Scenario: Duq delegates a multi-step browser workflow without bloating the main conversation
- **GIVEN** Duq running with `CheapEngine` wired into `ui_task` and headless Chrome or a paired node browser available
- **WHEN** the owner asks Duq to perform a multi-page browser lookup or form workflow requiring several observations and actions
- **THEN** the primary engine invokes `ui_task(domain="browser", ...)`, `CheapEngine` executes intermediate `browser_*` steps in a continuous chunk and calls `ui_finish`, and the primary engine receives a compact outcome (`status=completed`, `steps_used`, final `url`/`title`/`snapshot_id`, and summary) without intermediate trees or screenshots entering the main turn context

#### Scenario: Pipeline: ui_task executes multi-chunk browser workflows, pins target, and falls back to text-only on vision rejection
- **GIVEN** `UITaskTool` wired with in-memory `nest.Browser` and `nodes.Browser` behind `approval.Gate` and a scripted `CheapEngine`
- **WHEN** `ui_task` runs a multi-chunk browser workflow targeting a paired node (including inner tool calls that omit `target`), `CheapEngine` rejects a `vision=true` image request with `engine.ErrMediaUnsupported`, and finishes via `ui_finish(status="completed", ...)`
- **THEN** `ui_task` executes with `Consequences: false`, pins every inner call to the resolved node, compacts intermediate trees into a sliding 2-snapshot window, retries seamlessly with `vision=false` on `engine.ErrMediaUnsupported`, and returns `status=completed` with typed snapshot metadata and summary
