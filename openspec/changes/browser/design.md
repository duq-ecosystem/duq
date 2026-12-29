# Design: browser

## Context

See `proposal.md` for motivation. Four architectural facts shape this design:

1. **WAN latency kills raw CDP tunneling:** A single browser interaction requires 20–50 low-level CDP round-trips (`Accessibility.getFullAXTree`, `DOM.resolveNode`, `Input.dispatchMouseEvent`, layout stability checks). Forwarding raw CDP sockets between `P-1` and a remote home `duq-node` adds seconds of RTT lag per click. Running CDP locally inside `duq-node` and `duq nest` over `127.0.0.1` reduces batch execution to milliseconds and sends a single compressed snapshot across `grpctunnel`.
2. **Strict two-way decoupling between `cua` and `duq`:**
   - `github.com/duq-ecosystem/cua` is a general-purpose open-source Go library: it MUST NOT contain any Duq terminology, Duq default directories, HUD/tunnel concepts, or Duq dependencies.
   - `duq` MUST NOT leak `cua` names or types into its core, ports, tools, or Protobuf contracts (`A-2`, `A-3`). `duq` defines its own domain value package `internal/ui` and `proto/duq/ui/v1/ui.proto`; only the outer host adapters (`pkg/node/local` and `internal/nest/host`, enforced by `.golangci.yaml` `depguard` rule `only-cua`) import `github.com/duq-ecosystem/cua` and translate between `internal/ui` and `cua`.
3. **Multimodal tool results across engines:** `internal/connectors/mcp/client.go` currently turns `*sdk.ImageContent` into `"[image]"`, `tools.Result` holds only `Content string`, and OpenAI Chat Completions rejects `image_url` inside `role: "tool"` messages (`400 Invalid Request`). Meanwhile, storing raw base64 screenshots from 20 sequential UI steps in Postgres `events` would bloat `P-2` and bust `prompt-cache`.
4. **Underlying CDP client:** `github.com/chromedp/chromedp` + `github.com/chromedp/cdproto` is actively maintained for Chrome 144+, `CGO_ENABLED=0`, and minimal.

## Goals / Non-Goals

**Goals:**
- Publish `github.com/duq-ecosystem/cua` (`cua` + `cua/browser`) as a zero-Duq-coupling, Apache-2.0, `CGO_ENABLED=0` open-source Go library (`README.md` with CI/license/Go/`pkg.go.dev` badges and Mermaid diagram, `LICENSE`, `CONTRIBUTING.md`, `SECURITY.md`, `CODE_OF_CONDUCT.md`, `.golangci.yaml`, and `<3m` GitHub Actions CI).
- Keep `duq` completely independent of `cua` outside the two edge host adapters (`pkg/node/local` and `internal/nest/host`) via `internal/ui` and `proto/duq/ui/v1/ui.proto`.
- Provide one identical 3-tool browser contract (`browser_tabs`, `browser_snapshot`, `browser_act`) across `target="nest"` and any paired `duq-node`.
- Deliver tool-returned images (`tools.Blob`) to `claude`, `antigravity`, and vision-capable `native` models during the active step without bloating `events`.

**Non-Goals:**
- Desktop OS window/UI automation (`AT-SPI2` / Win32 `UIA` / Duck HUD mouse takeover) — delivered in the follow-up `device-actions` change (`cua/desktop`).
- Embedded LLM reasoning inside `cua` or `duq-node` (`A-1`, `A-8`).
- URL filtering, content guards, or CAPTCHA solvers.

## Decisions

### 1. Project-agnostic `github.com/duq-ecosystem/cua` (`cua` + `cua/browser`)
- **Root package `cua` (stdlib only, zero Duq references):**
  - `Element`: `Ref` (`"e1"`, `"e2"`, ...), `Role`, `Name`, `Value`, `States []string`, `Bounds Rect` (`X, Y, W, H int`).
  - `Snapshot`: `ID`, `URL`, `Title`, `Elements []Element`, `Text()` (compact `@e1 [button] "Sign in" (420,310 88x36)` formatting), `JPEG []byte`, `Width, Height int`.
  - `RenderMarks(img image.Image, elements []Element, maxEdge int, quality int) ([]byte, int, int, error)`: pure-Go (`image/draw`, `image/jpeg`, bilinear downscale to `maxEdge <= 1280`) Set-of-Marks renderer using an embedded 5x7 bitmap glyph atlas.
  - `Act` contract: `Action` (`Kind`: `click`, `double_click`, `right_click`, `hover`, `fill`, `type`, `press`, `select`, `scroll`, `drag`, `navigate`, `eval_js`, `wait_settle`), generic `Hooks{ OnStep func(index int, act Action, bounds *Rect), ShouldInterrupt func() (reason string, stop bool) }`, and `ActResult{ Completed int, Interrupted bool, InterruptReason string, EvalOutput string, Snapshot Snapshot }`.
- **Subpackage `cua/browser` (`chromedp` + `cdproto`):**
  - `ModeManaged`: locates a system Chromium-family/Lightpanda binary (or explicit `BinaryPath`) and runs with caller-provided `UserDataDir` (defaulting to a neutral OS temp/cache directory when omitted).
  - `ModeAttach`: reads `<ProfileDir>/DevToolsActivePort` (Chrome 144+ `chrome://inspect/#remote-debugging`) or dials an explicit `CDPEndpoint`.
  - Queries `accessibility.GetFullAXTree` + visible bounding boxes, assigns `e1..eN` refs mapped to `cdp.BackendNodeID`, and implements event-driven `wait_settle` (`A-18`) via CDP lifecycle/DOM mutation quiescence without `time.Sleep`.

### 2. Anti-Corruption Layer & Port Boundaries in `duq` (`A-2`, `A-3`, `A-4`)
- `proto/duq/ui/v1/ui.proto` defines Duq's own wire messages (`Tab`, `BrowserTabsRequest`, `BrowserTabsResponse`, `Rect`, `Element`, `Snapshot`, `BrowserSnapshotRequest`, `Action`, `BrowserActRequest`, `ActResult`).
- `internal/ui` (stdlib-only port value package) defines Duq's domain structs (`Tab`, `Rect`, `Element`, `Snapshot`, `Action`, `ActResult`, `TabsRequest`, `SnapshotRequest`, `ActRequest`).
- `internal/nodes` defines 3-method `nodes.Browser` and `internal/nest` defines 3-method `nest.Browser` (`A-4`), consuming `internal/ui` values only.
- `pkg/node/local` and `internal/nest/host` are the **only** packages in `duq` permitted by `.golangci.yaml` (`only-cua` `depguard` rule) to import `github.com/duq-ecosystem/cua/...`, mapping `internal/ui` <-> `cua`.
- `internal/ui/tools` implements `browser_tabs`, `browser_snapshot`, and `browser_act` (`Consequences: false`) against `nest.Browser` and `nodes.Browser` with zero knowledge of `cua`.

### 3. Ephemeral multimodal `tools.Result.Blobs`
- `internal/tools` gains `type Blob struct { Name, MimeType string; Data []byte }` and `Result.Blobs []Blob`.
- `proto/duq/engine/v2/engine.proto` adds `message ToolBlob` and `repeated ToolBlob blobs = 4` on `ToolResult`.
- `internal/connectors/mcp` decodes `*sdk.ImageContent` into `Result.Blobs` while recording `[image: <mime>, <bytes> bytes]` in `Result.Content`.
- `internal/engine/mcpbridge` sends `&mcp.ImageContent` to `claude`/`antigravity` on the live call while recording only `[image: ...]` in `Taken()` journal parts.
- `internal/engine/native` keeps `role: "tool"` text-only and appends one trailing `role: "user"` `image_url` message for the active `Step` round only.

## Risks / Trade-offs

- **[Chrome 136+ blocks `--remote-debugging-port` on default profile]** → `ModeManaged` uses a dedicated persistent profile directory, while `ModeAttach` uses Chrome 144+'s `DevToolsActivePort` (`chrome://inspect/#remote-debugging`) and returns clear guidance when not yet enabled.
- **[Text-only `native` model configured in `models.json`]** → `browser_snapshot` defaults to `vision: false` (pure `@e1..@eN` AXTree text); `vision: true` attaches Set-of-Marks JPEG only when requested.
- **[Stale `@eN` refs after SPA navigation]** → `Snapshot.ID` is checked on `Act`; if an element vanished mid-batch, `Act` stops at that step and returns the refreshed `Snapshot`.
