# browser Specification

## Purpose

Allows Duq to operate headless and live web browsers symmetrically across the server (`duq nest`) and paired client devices (`duq-node`) behind library-agnostic UI ports, combining compressed accessibility-tree snapshots (`@e1..@eN`), on-demand Set-of-Marks visual frames, and fast local action batching without vendor lock-in.

## Requirements

### Requirement: Symmetrical browser tabs, snapshots, and batched actions across nest and nodes
`proto/duq/ui/v1/ui.proto`, `NodeService`, and `NestService` SHALL define `BrowserTabs`, `BrowserSnapshot`, and `BrowserAct` behind `nodes.Browser` and `nest.Browser` ports (`A-4`) over `internal/ui`. Only `pkg/node/local` and `internal/nest/host` (`A-3`) SHALL import `github.com/duq-ecosystem/cua/browser`, defaulting headed nodes to `browser.ModeAuto` (`Duq` tab group + presence frame) and returning `@e1..@eN` snapshots, SoM JPEGs, and `wait_settle` (`A-18`).

#### Scenario: Duq navigates and extracts information in the server headless browser
- **GIVEN** the production installation with `duq nest` running and Chromium available on the server host
- **WHEN** the owner asks Duq to open a web page on the server, inspect its interactive elements, and perform a multi-step navigation or form lookup
- **THEN** Duq invokes `browser_tabs`, `browser_snapshot`, and `browser_act` with `target="nest"` without approval cards, receives `@e1..@eN` accessibility snapshots (and a Set-of-Marks image when `vision=true`), and answers with the page result

#### Scenario: Duq operates a browser on a paired client node
- **GIVEN** a paired online `duq-node` device (`laptop` or `pc`) with a local Chrome or Edge browser (live open browser via `Duq Browser Bridge` extension in the yellow `"Duq"` tab group, attached `DevToolsActivePort` / CDP session, or managed profile fallback)
- **WHEN** the owner asks Duq to open or inspect a tab on that device and execute a batched interaction (`click`, `fill`, `type`, `press`, `select`, `hover`, `scroll`, `navigate`, `eval_js`, `wait_settle`)
- **THEN** Duq invokes `browser_tabs` / `browser_act` targeting that node over its reverse tunnel, groups agent tabs inside the existing browser window under `"Duq"` with the `Duq` presence frame, and receives the updated post-action `@e1..@eN` snapshot in one round-trip

#### Scenario: Pipeline: Browser RPCs round-trip over node and nest reverse tunnels and enforce library isolation
- **WHEN** `nodes/link.Link` and `nest/link.Link` call `BrowserTabs`, `BrowserSnapshot` (with and without `vision=true`), and `BrowserAct` over `bufconn`, and `golangci-lint run` checks `depguard` boundaries
- **THEN** both tunnels round-trip tab metadata, `@e1..@eN` elements, Set-of-Marks JPEG bytes, batch outcomes, and updated snapshots, map unconfigured runners or disconnected peers to `codes.FailedPrecondition` or `ErrNotConnected`, and `depguard` refuses any import of `github.com/duq-ecosystem/cua` outside `pkg/node/local` and `internal/nest/host`

#### Scenario: Pipeline: Headed node browser configures Duq presence overlay while headless browser leaves presence unset
- **GIVEN** `pkg/node/local` resolving `browser.Config` for headed auto/managed, attached, and headless managed node sessions
- **WHEN** `resolveBrowserConfig` builds the `cua/browser` configuration
- **THEN** headed auto, managed, and attached configurations set `PresenceLabel="Duq"` and `PresenceColor="#FACC15"`, whereas headless configurations leave `PresenceLabel` empty

#### Scenario: Pipeline: Headed node browser defaults to ModeAuto and installs Chrome extension bridge
- **GIVEN** `pkg/node/local` and `cmd/duq-node` configured with an isolated user config directory and a headed desktop environment
- **WHEN** `resolveBrowserConfig` resolves an unset `Mode`, `InstallBrowserExtension` unpacks the MV3 extension and Native Messaging manifests, and `duq-node browser-bridge` serves Native Messaging stdio
- **THEN** unset headed `Mode` resolves to `browser.ModeAuto` with `"Duq"` `#FACC15` presence while headless resolves to `browser.ModeManaged`, `InstallBrowserExtension` writes deterministic `Duq Browser Bridge` MV3 assets (including `#09090B` / `#FACC15` brand icons and `"groupColor": "yellow"`) and `com.duq.cua_browser.json` manifests across Linux/macOS/Windows without touching real `os.UserConfigDir` under synthetic `env`, and `browser-bridge` proxies `extension-bridge.json` discovery frames over stdio

### Requirement: Built-in browser tools with unified target routing and zero censorship
`internal/ui/tools` SHALL expose `browser_tabs`, `browser_snapshot`, and `browser_act` with `Consequences: false` (`A-12`), routing `target="nest"` (default when omitted) to `nest.Browser` and paired node slugs or UUIDs to `nodes.Browser`. When `vision=true`, `tools.Result.Blobs` SHALL carry the Set-of-Marks JPEG frame alongside the `@e1..@eN` text. No URL allowlist, domain blocklist, or content guard SHALL restrict navigation.

#### Scenario: Pipeline: Built-in browser tools route between nest and paired nodes and attach vision blobs
- **GIVEN** `uitools` wired with in-memory `nest.Browser` and `nodes.Browser` behind `approval.Gate`
- **WHEN** `browser_tabs`, `browser_snapshot` (`vision=true`), and `browser_act` are invoked for `"nest"` and for a paired node slug/UUID
- **THEN** all three tools execute with `Consequences: false` without recording pending approvals, route accurately to `nest` or the resolved node, return `@e1..@eN` text plus JPEG `tools.Blob` in `Result.Blobs` when `vision=true`, and return `IsError: true` on invalid arguments or offline targets

### Requirement: Pre-seeded native MCP browser UI executor over CheapEngine
When `uitools.Config.CheapEngine` is set, `internal/ui/tools` SHALL expose `ui_task` (`Consequences: false`, `domain="browser"|"screen"|"all"`, optional `keep_opened_tabs`) running one `CheapEngine.Step` (`A-11`, `A-22`) over a uniform pinned schema, prefetching the initial frame (`vision=false`), auto-closing opened tabs unless `keep_opened_tabs=true`, signaling `EndSession: true` on exit, and retrying `vision=false` on `engine.ErrMediaUnsupported`.

#### Scenario: Duq executes a pre-seeded multi-step browser workflow without bloating the main conversation
- **GIVEN** Duq running with `CheapEngine` wired into `ui_task` and headless Chrome or a paired node browser available
- **WHEN** the owner asks Duq to perform a multi-page browser lookup or form workflow requiring several observations and actions
- **THEN** `ui_task(domain="browser", ...)` prefetches the initial browser tab state in Go, executes intermediate `browser_*` steps in one native `CheapEngine.Step`, auto-closes temporary task-opened tabs on completion, ends the HUD UI session immediately, and returns a compact outcome without intermediate trees or screenshots entering the main turn context

#### Scenario: Pipeline: ui_task executes pre-seeded single-step browser workflows, pins target, and falls back to text-only on vision rejection
- **GIVEN** `UITaskTool` wired with in-memory `nest.Browser` and `nodes.Browser` behind `approval.Gate` and a scripted `CheapEngine`
- **WHEN** `ui_task` runs a browser workflow targeting a paired node (including inner tool calls that omit `target`), `CheapEngine` rejects a `vision=true` image request with `engine.ErrMediaUnsupported`, and completes with temporary opened tabs
- **THEN** `ui_task` executes with `Consequences: false`, injects the pre-seeded initial tab/snapshot state into the first `CheapEngine.Step` prompt, pins every inner call to the resolved node, retries seamlessly with `vision=false` on `engine.ErrMediaUnsupported`, auto-closes task-opened tabs unless `keep_opened_tabs=true`, signals `EndSession: true`, and returns `status=completed` with typed snapshot metadata and summary

### Requirement: Final unmarked screenshot capture on ui_task completion
`ui_task` SHALL accept optional `capture_screenshot` (default `false`). When `capture_screenshot` is `true` and the task completes (`status=completed`), `ui_task` SHALL capture one unmarked (`vision=true`, `marks=false`) JPEG screenshot of the active tab or window before auto-closing temporary tabs or windows and attach it to `tools.Result.Blobs`.

#### Scenario: Pipeline: ui_task captures unmarked final screenshot before closing temporary tabs
- **WHEN** `ui_task(domain="browser", capture_screenshot=true)` opens a temporary tab, runs its steps, and finishes with `status=completed`
- **THEN** `ui_task` captures one `vision=true, marks=false` JPEG on the active tab before auto-closing the opened tab and ending the session, and returns the JPEG in `tools.Result.Blobs`

#### Scenario: Headless browser chart screenshot sent to owner via send_file blob_id
- **GIVEN** the production installation with `duq nest` running headless Chromium
- **WHEN** a turn captures a rendered chart screenshot via `browser_snapshot(vision=true, marks=false)` or `ui_task(domain="browser", capture_screenshot=true)` and calls `send_file` with `blob_id="latest"`
- **THEN** Duq delivers the clean JPEG chart photo directly without base64 transcription and leaves zero leaked browser tabs on `nest`
