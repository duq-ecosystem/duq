# Design: browser

## Context

See `proposal.md` for motivation. Three architectural facts shape this design:

1. **WAN latency kills raw CDP tunneling:** A single browser interaction requires 20–50 low-level CDP round-trips (`Accessibility.getFullAXTree`, `DOM.resolveNode`, `Input.dispatchMouseEvent`, layout stability checks). Forwarding raw CDP sockets between `P-1` and a remote home `duq-node` adds seconds of RTT lag per click. Running CDP locally inside `duq-node` and `duq nest` over `127.0.0.1` reduces batch execution to milliseconds and sends a single compressed snapshot across `grpctunnel`.
2. **Multimodal tool results across engines:** `internal/connectors/mcp/client.go` currently turns `*sdk.ImageContent` into `"[image]"`, `tools.Result` holds only `Content string`, and OpenAI Chat Completions rejects `image_url` inside `role: "tool"` messages (`400 Invalid Request`). Meanwhile, storing raw base64 screenshots from 20 sequential UI steps in Postgres `events` would bloat `P-2` and bust `prompt-cache`.
3. **Open-source library isolation (`github.com/duq-ecosystem/cua`):** Existing Go tools like `pinchtab` lock their CDP code in `internal/*` and bundle dashboards and censorship filters, while `go-rod` has stalled behind recent Chrome 144+ CDP updates. `github.com/chromedp/chromedp` + `github.com/chromedp/cdproto` is actively updated, `CGO_ENABLED=0`, and minimal.

## Goals / Non-Goals

**Goals:**
- Publish `github.com/duq-ecosystem/cua` (`cua` + `cua/browser`) as a clean, Apache-2.0, `CGO_ENABLED=0` open-source Go library styled after `duq`'s open-source standards (`README.md` with CI/license/Go/`pkg.go.dev` badges and Mermaid diagram, `LICENSE`, `CONTRIBUTING.md`, `SECURITY.md`, `CODE_OF_CONDUCT.md`, `.golangci.yaml`, and `<3m` GitHub Actions CI).
- Provide one identical 3-tool browser contract (`browser_tabs`, `browser_snapshot`, `browser_act`) across `target="nest"` and any paired `duq-node`.
- Deliver tool-returned images (`tools.Blob`) to `claude`, `antigravity`, and vision-capable `native` models during the active step without bloating `events`.

**Non-Goals:**
- Desktop OS window/UI automation (`AT-SPI2` / Win32 `UIA` / Duck HUD mouse takeover) — delivered in the follow-up `device-actions` change (`cua/desktop`).
- Embedded LLM reasoning inside `cua` or `duq-node` (`A-1`, `A-8`).
- URL filtering, content guards, or CAPTCHA solvers.

## Decisions

### 1. Open-source `github.com/duq-ecosystem/cua` (`cua` + `cua/browser`)
- **Root package `cua` (stdlib only):**
  - `Element`: `Ref` (`"e1"`, `"e2"`, ...), `Role`, `Name`, `Value`, `States []string`, `Bounds Rect` (`X, Y, W, H int`).
  - `Snapshot`: `URL`, `Title`, `Elements []Element`, `Text()` (compact `@e1 [button] "Sign in" (420,310 88x36)` formatting), `JPEG []byte`, `Width, Height int`.
  - `RenderMarks(img image.Image, elements []Element, maxEdge int, quality int) ([]byte, int, int, error)`: pure-Go (`image/draw`, `image/jpeg`, bilinear downscale to `maxEdge <= 1280`) Set-of-Marks renderer drawing high-contrast bounding boxes and numeric `eN` tags without CGO or external font files (embedded bitmap glyph atlas).
  - `Act` contract: `Action` (`Kind`: `click`, `double_click`, `right_click`, `hover`, `fill`, `type`, `press`, `select`, `scroll`, `drag`, `navigate`, `eval_js`, `wait_settle`; `Ref`, `X`, `Y`, `Text`, `Key`, `DeltaX`, `DeltaY`, `TimeoutMs`), `Hooks{ OnStep func(index int, act Action, bounds *Rect), ShouldInterrupt func() (reason string, stop bool) }`, and `ActResult{ Completed int, Interrupted bool, InterruptReason string, EvalOutput string, Snapshot Snapshot }`.
- **Subpackage `cua/browser` (`chromedp` + `cdproto`):**
  - **Connection modes:**
    - `ModeManaged`: locates Chrome, Chromium, Edge, or Lightpanda binary (or explicit configured binary/CDP URL) and launches headless (default on `duq nest`) or headed/headless on `duq-node` with a persistent `UserDataDir` so logins and cookies survive restarts.
    - `ModeAttach`: reads `<UserProfile>/DevToolsActivePort` (Chrome 144+ `chrome://inspect/#remote-debugging` live attach) or dials an explicit `ws://127.0.0.1:...` / `http://127.0.0.1:...` CDP endpoint to control the owner's live tabs without closing their browser.
  - **Semantic AXTree pruning + geometry:** queries `accessibility.GetFullAXTree` and resolves visible bounding boxes for interactive roles (`button`, `link`, `textbox`, `searchbox`, `combobox`, `checkbox`, `radio`, `switch`, `tab`, `menuitem`, `slider`, `option`) plus non-empty headings/landmarks, assigning deterministic `e1..eN` refs mapped in-memory to `cdp.BackendNodeID` for the current tab snapshot.
  - **Event-driven `wait_settle` (`A-18`):** listens to CDP lifecycle/network/DOM mutation quiescence bounded by `TimeoutMs` (default `1500ms`, capped at `15000ms`) with an injected clock/context — zero `time.Sleep` polling.

### 2. Ephemeral multimodal `tools.Result.Blobs`
- `internal/tools` gains `type Blob struct { Name, MimeType string; Data []byte }` and `Result.Blobs []Blob` (keeping `internal/tools` stdlib-only per `.golangci.yaml`).
- `proto/duq/engine/v2/engine.proto` adds `message ToolBlob { string name = 1; string mime_type = 2; bytes data = 3; }` and `repeated ToolBlob blobs = 4` on `ToolResult` (wire-compatible additive field, passes `buf breaking`).
- `internal/connectors/mcp` appends `tools.Blob{MimeType: c.MIMEType, Data: c.Data}` for each `*sdk.ImageContent` (bounded by `DUQ_MEDIA_MAX_BYTES`) while keeping a concise `[image: <mime>, <bytes> bytes]` line in `Result.Content`.
- `internal/engine/mcpbridge` translates `res.Blobs` into `&mcp.ImageContent{MIMEType: b.MimeType, Data: b.Data}` in the live `*mcp.CallToolResult` returned to `claude` or `antigravity`, while `st.calls[slot]` records `dialog.ToolCalled` with the text + `[image: ...]` note only — keeping Postgres `events` free of multi-megabyte ephemeral screenshots.
- `internal/engine/native` keeps `role: "tool"` text-only (as required by Chat Completions) and, when any tool call in the current round returned image `Blobs`, appends one `role: "user"` message holding `image_url` data URIs labeled with their tool name and call ID for the active `Step` request only.

### 3. Port boundaries (`A-2`, `A-3`, `A-4`) and shared `cua.proto`
- `proto/duq/cua/v1/cua.proto` defines `Tab`, `BrowserTabsRequest`, `BrowserTabsResponse`, `Rect`, `Element`, `Snapshot`, `BrowserSnapshotRequest`, `Action`, `BrowserActRequest`, and `ActResult`.
- `duq.node.v1.NodeService` and `duq.nest.v1.NestService` import `duq/cua/v1/cua.proto` and add `BrowserTabs`, `BrowserSnapshot`, and `BrowserAct`.
- `internal/nodes` adds `type Browser interface` (3 methods) and `internal/nest` adds `type Browser interface` (3 methods), respecting the 5-method `interfacebloat` ceiling (`A-4`).
- `internal/cua/tools` implements `browser_tabs`, `browser_snapshot`, and `browser_act` (`Consequences: false`, `Bounded: false`) taking `nest.Browser` and `nodes.Browser` plus node slug/UUID resolution.
- `Dockerfile` / server installation ensures headless Chromium is available to `duq nest` on the host (or configured via `DUQ_BROWSER_BIN` if custom), without inflating CI beyond the 3-minute cutoff.

## Risks / Trade-offs

- **[Chrome 136+ blocks `--remote-debugging-port` on default profile]** → `cua/browser` supports both `ModeManaged` (dedicated persistent Duq profile directory that always allows CDP) and `ModeAttach` via Chrome 144+'s `DevToolsActivePort` (`chrome://inspect/#remote-debugging`), returning a clear diagnostic message telling the owner how to enable live attach if `ModeAttach` is requested before permission is toggled.
- **[Text-only `native` model configured in `models.json`]** → `browser_snapshot` defaults to `vision: false` (pure `@e1..@eN` AXTree text), which works with 100% of text and multimodal models at ~1,000 tokens; `vision: true` attaches Set-of-Marks JPEG only when requested.
- **[Stale `@eN` refs after SPA navigation]** → Every `Snapshot` carries a monotonic `snapshot_id`; `Act` validates `snapshot_id` when provided (or resolves against the latest snapshot) and stops the batch immediately with the refreshed `Snapshot` if the target node vanished.
