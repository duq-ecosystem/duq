## MODIFIED Requirements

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
