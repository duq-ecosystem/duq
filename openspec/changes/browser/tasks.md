# Tasks: browser

## 1. Standalone Open-Source Library `github.com/duq-ecosystem/cua` (`cua` + `cua/browser`)

- [x] 1.1 Create public Apache-2.0 repository `github.com/duq-ecosystem/cua` with zero Duq-specific references, `README.md` (CI, License, Go version, `pkg.go.dev` badges, Mermaid architecture diagram, usage examples), `LICENSE`, `CONTRIBUTING.md`, `SECURITY.md`, `CODE_OF_CONDUCT.md`, `.golangci.yaml`, and `<3m` `.github/workflows/ci.yaml` (including a check that no identifier/comment references Duq internals), verifying CI passes
- [x] 1.2 Implement stdlib-only root package `cua` (`Element`, `Rect`, `Snapshot.Text()`, pure-Go `RenderMarks` Set-of-Marks JPEG overlay renderer `<=1280px`, `Action`, generic `Hooks{OnStep, ShouldInterrupt}`, `ActResult`) and verify `go test -race ./...` passes
- [x] 1.3 Implement `cua/browser` on `github.com/chromedp/chromedp` + `cdproto` (`ModeManaged` and `ModeAttach` via `DevToolsActivePort`/CDP URL, `Tabs`/`OpenTab`/`ActivateTab`/`CloseTab`, `Accessibility.getFullAXTree` pruning to `@e1..@eN` with geometry, `Act` batch runner with event-driven `wait_settle`), tag `v0.1.0`, and verify headless Chromium tests and `CGO_ENABLED=0` cross-builds pass in `<3m` CI

## 2. Ephemeral Multimodal `tools.Result.Blobs` in `duq`

- [x] 2.1 Add `tools.Blob` and `Result.Blobs` in `internal/tools`, add `ToolBlob` + `repeated ToolBlob blobs = 4` to `duq.engine.v2.ToolResult` in `proto/duq/engine/v2/engine.proto`, regenerate `internal/gen`, and verify `buf lint proto` and `internal/engine/remote` unit tests pass
- [x] 2.2 Decode `*sdk.ImageContent` into `tools.Result.Blobs` in `internal/connectors/mcp`, emit `*mcp.ImageContent` in `internal/engine/mcpbridge` (keeping `Taken()` journal `ToolResponse` parts compact with `[image: <mime>, <bytes> bytes]`), and inject trailing `role: "user"` `image_url` data URIs for active-step tool images in `internal/engine/native`, verifying `Pipeline: MCP client, remote engine, mcpbridge, and native engine deliver tool result image blobs` passes under `go test -short -race ./...`

## 3. Library-Agnostic `internal/ui` Ports, Anti-Corruption Host Adapters, and Built-In Tools

- [x] 3.1 Create `proto/duq/ui/v1/ui.proto` and `internal/ui` (stdlib-only domain types with zero `cua` coupling), add `BrowserTabs`, `BrowserSnapshot`, and `BrowserAct` RPCs to `proto/duq/node/v1/node.proto` and `proto/duq/nest/v1/nest.proto`, regenerate `internal/gen`, and verify `buf lint proto` passes
- [x] 3.2 Implement 3-method `nodes.Browser` and `nest.Browser` ports, translate `internal/ui` <-> `cua/browser` exclusively inside `pkg/node/local` and `internal/nest/host` (enforced by `.golangci.yaml` `only-cua` `depguard` rule), and verify `Pipeline: Browser RPCs round-trip over node and nest reverse tunnels and enforce library isolation` and `Pipeline: Nest link and daemon serve BrowserTabs, BrowserSnapshot, and BrowserAct` pass
- [x] 3.3 Implement `internal/ui/tools` (`browser_tabs`, `browser_snapshot`, `browser_act` with `Consequences: false`, unified `target` routing, and `vision=true` JPEG `tools.Blob` attachment), wire in `cmd/duq` and `cmd/duq-node`, update `AGENTS.md` and `docs/capabilities.md`, and verify `golangci-lint run`, `openspec validate --all --strict`, and `go test -short -race -count=1 ./...` pass

## Production verification

- [ ] Deploy to production (ensuring headless Chromium is present on the server host for `duq nest`), verify `browser_tabs`, `browser_snapshot` (text + `vision=true` Set-of-Marks), and `browser_act` on `target="nest"` and on a paired `duq-node` device (`laptop`/`pc`) via real Telegram (`A-13`), and archive the `browser` OpenSpec change
