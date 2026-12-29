# Proposal: browser

## Why

Duq cannot yet operate a web browser or inspect visual images returned by tools. To reach Skydive-class speed and reliability without vendor lock-in across both the always-on server (`duq nest`) and the owner's paired devices (`duq-node`), Duq needs structural accessibility-tree snapshots (`@e1..@eN`), on-demand Set-of-Marks visual frames, local action batching with event-driven DOM stabilization, and end-to-end multimodal image support in `tools.Result`.

## What Changes

- Author and publish the standalone, project-agnostic open-source Apache-2.0 Go library **`github.com/duq-ecosystem/cua`** (`CGO_ENABLED=0`) containing zero Duq-specific concepts, paths, or dependencies:
  - Root package `cua` (stdlib-only): compact semantic element tree (`Snapshot`, `Element` with `@e1..@eN` refs and bounding boxes), pure-Go Set-of-Marks JPEG overlay renderer (`<=1280px` longest edge), and local `Act` batch executor with event-driven `wait_settle` (no `time.Sleep`) and generic `Hooks{OnStep, ShouldInterrupt}` returning an updated `Snapshot` in the same call.
  - Subpackage `cua/browser` built on `github.com/chromedp/chromedp` and `github.com/chromedp/cdproto`: supports **Managed** mode (launching headless or headed Chrome/Edge/Chromium/Lightpanda with a caller-supplied persistent profile directory) and **Attach** mode (attaching to an existing live browser via `DevToolsActivePort` or explicit CDP WebSocket/HTTP endpoint).
- Add multimodal image delivery to tool results in `P-1`:
  - Add `tools.Blob` (`Name`, `MimeType`, `Data`) and `Blobs []Blob` to `tools.Result` in `internal/tools`, and `repeated ToolBlob blobs = 4` to `duq.engine.v2.ToolResult`.
  - Forward `*sdk.ImageContent` in `internal/connectors/mcp` into `tools.Result.Blobs` instead of dropping image bytes into a static `"[image]"` placeholder.
  - Forward `tools.Result.Blobs` across `internal/engine/remote`, emit `*mcp.ImageContent` blocks in `internal/engine/mcpbridge` (serving `claude` and `antigravity`), and inject a trailing `role: "user"` multimodal `image_url` message after `role: "tool"` messages within the active step of `internal/engine/native` (avoiding OpenAI Chat Completions' rejection of `image_url` inside `role: "tool"`).
  - Keep raw tool-result image bytes ephemeral to the active step while recording the textual snapshot and a compact `[image: <mime>, <bytes> bytes]` note in the journal so Postgres `events` and `prompt-cache` remain lean.
- Define Duq's own library-agnostic UI domain types in `internal/ui` and `proto/duq/ui/v1/ui.proto`, and add `BrowserTabs`, `BrowserSnapshot`, and `BrowserAct` RPCs to `duq.node.v1.NodeService` and `duq.nest.v1.NestService` behind 3-method port interfaces `nodes.Browser` and `nest.Browser` (`A-4`).
- Isolate `github.com/duq-ecosystem/cua` strictly behind anti-corruption host adapters (`pkg/node/local` and `internal/nest/host` only, enforced by `depguard` rule `only-cua` per `A-3`), and expose built-in tools `browser_tabs`, `browser_snapshot`, and `browser_act` (`Consequences: false`, unified `target` accepting `"nest"` or any paired node slug/UUID) in `internal/ui/tools`.

## What is stored

- Zero new Postgres tables.
- Managed browser profile directories (cookies, local storage, session state) reside on the target host filesystem outside `P-2` (`A-6`).
- Raw screenshot bytes returned inside `tools.Result.Blobs` are delivered to the model during the active step and are not persisted in `events`.

## What is deliberately absent

- No Duq-specific types, defaults, HUD knowledge, or tunnel concepts inside `github.com/duq-ecosystem/cua`, and no `cua` types or package names leaked into Duq's core, ports, tools, or Protobuf schemas.
- No URL allowlists, domain blocks, content guards, or censorship filters.
- No CAPTCHA bypassers or third-party challenge solvers.
- No nested LLM agent loop inside `cua`, `duq-node`, or `duq nest` (`A-1`, `A-8`).
- No Node.js, Python, or Playwright runtime requirement on client machines.

## Capabilities

### New Capabilities
- `browser`: Symmetrical browser operation (`browser_tabs`, `browser_snapshot`, `browser_act`) across `duq nest` (headless server browser) and paired `duq-node` devices (managed or attached live browser) behind Duq's library-agnostic UI ports.

### Modified Capabilities
- `images-and-files`: Multimodal `tools.Result.Blobs` delivery across MCP connectors, `EngineService` (`ToolResult`), `mcpbridge`, and `native` without persisting ephemeral tool screenshots in `events`.
- `nest`: 3-method `nest.Browser` port interface and `BrowserTabs`, `BrowserSnapshot`, `BrowserAct` RPCs on `NestService`.

## Impact

- New open-source repository: `github.com/duq-ecosystem/cua` (`cua`, `cua/browser`, Apache-2.0, zero Duq coupling, README, `<3m` CI).
- Affected `duq` files and packages: `proto/duq/ui/v1/ui.proto`, `proto/duq/engine/v2/engine.proto`, `proto/duq/node/v1/node.proto`, `proto/duq/nest/v1/nest.proto`, `internal/tools`, `internal/connectors/mcp`, `internal/engine/remote`, `internal/engine/mcpbridge`, `internal/engine/native`, `internal/ui`, `internal/ui/tools`, `internal/nest`, `internal/nest/link`, `internal/nest/daemon`, `internal/nest/host`, `internal/nodes`, `internal/nodes/link`, `pkg/node`, `pkg/node/local`, `cmd/duq`, `cmd/duq-node`, `go.mod`, `.golangci.yaml`, `docs/capabilities.md`, `AGENTS.md`.
