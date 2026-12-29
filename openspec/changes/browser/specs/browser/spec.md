# browser Specification

## Purpose

Allows Duq to operate headless and live web browsers symmetrically across the server (`duq nest`) and paired client devices (`duq-node`) behind library-agnostic UI ports, combining compressed accessibility-tree snapshots (`@e1..@eN`), on-demand Set-of-Marks visual frames, and fast local action batching without vendor lock-in.

## ADDED Requirements

### Requirement: Symmetrical browser tabs, snapshots, and batched actions across nest and nodes
`proto/duq/ui/v1/ui.proto`, `duq.node.v1.NodeService`, and `duq.nest.v1.NestService` SHALL define `BrowserTabs`, `BrowserSnapshot`, and `BrowserAct` behind 3-method `nodes.Browser` and `nest.Browser` ports (`A-4`) over `internal/ui` types. Only `pkg/node/local` and `internal/nest/host` (`A-3`) SHALL import `github.com/duq-ecosystem/cua/browser`, returning `@e1..@eN` elements, optional Set-of-Marks JPEG frames, event-driven `wait_settle` (`A-18`), and post-action snapshots.

#### Scenario: Duq navigates and extracts information in the server headless browser
- **GIVEN** the production installation with `duq nest` running and Chromium available on the server host
- **WHEN** the owner asks Duq to open a web page on the server, inspect its interactive elements, and perform a multi-step navigation or form lookup
- **THEN** Duq invokes `browser_tabs`, `browser_snapshot`, and `browser_act` with `target="nest"` without approval cards, receives `@e1..@eN` accessibility snapshots (and a Set-of-Marks image when `vision=true`), and answers with the page result

#### Scenario: Duq operates a browser on a paired client node
- **GIVEN** a paired online `duq-node` device (`laptop` or `pc`) with a local Chrome or Edge browser (managed profile or live attached session via `DevToolsActivePort` / CDP endpoint)
- **WHEN** the owner asks Duq to open or inspect a tab on that device and execute a batched interaction (`click`, `fill`, `type`, `press`, `select`, `hover`, `scroll`, `navigate`, `eval_js`, `wait_settle`)
- **THEN** Duq invokes `browser_tabs` / `browser_act` targeting that node over its reverse tunnel and receives the updated post-action `@e1..@eN` snapshot in one round-trip

#### Scenario: Pipeline: Browser RPCs round-trip over node and nest reverse tunnels and enforce library isolation
- **WHEN** `nodes/link.Link` and `nest/link.Link` call `BrowserTabs`, `BrowserSnapshot` (with and without `vision=true`), and `BrowserAct` over `bufconn`, and `golangci-lint run` checks `depguard` boundaries
- **THEN** both tunnels round-trip tab metadata, `@e1..@eN` elements, Set-of-Marks JPEG bytes, batch outcomes, and updated snapshots, map unconfigured runners or disconnected peers to `codes.FailedPrecondition` or `ErrNotConnected`, and `depguard` refuses any import of `github.com/duq-ecosystem/cua` outside `pkg/node/local` and `internal/nest/host`

### Requirement: Built-in browser tools with unified target routing and zero censorship
`internal/ui/tools` SHALL expose `browser_tabs`, `browser_snapshot`, and `browser_act` with `Consequences: false` (`A-12`), routing `target="nest"` (default when omitted) to `nest.Browser` and paired node slugs or UUIDs to `nodes.Browser`. When `vision=true`, `tools.Result.Blobs` SHALL carry the Set-of-Marks JPEG frame alongside the `@e1..@eN` text. No URL allowlist, domain blocklist, or content guard SHALL restrict navigation.

#### Scenario: Pipeline: Built-in browser tools route between nest and paired nodes and attach vision blobs
- **GIVEN** `uitools` wired with in-memory `nest.Browser` and `nodes.Browser` behind `approval.Gate`
- **WHEN** `browser_tabs`, `browser_snapshot` (`vision=true`), and `browser_act` are invoked for `"nest"` and for a paired node slug/UUID
- **THEN** all three tools execute with `Consequences: false` without recording pending approvals, route accurately to `nest` or the resolved node, return `@e1..@eN` text plus JPEG `tools.Blob` in `Result.Blobs` when `vision=true`, and return `IsError: true` on invalid arguments or offline targets
