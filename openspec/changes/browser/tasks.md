# Tasks: browser

## 1. Open-Source Library `github.com/duq-ecosystem/cua` (`cua` + `cua/browser`)

- [ ] 1.1 Create public Apache-2.0 repository `github.com/duq-ecosystem/cua` with `README.md` (CI, License, Go version, `pkg.go.dev` badges, Mermaid architecture diagram, usage examples), `LICENSE`, `CONTRIBUTING.md`, `SECURITY.md`, `CODE_OF_CONDUCT.md`, `.golangci.yaml`, and `<3m` `.github/workflows/ci.yaml`, verifying CI passes on initial scaffold
- [ ] 1.2 Implement stdlib-only root package `cua` (`Element`, `Rect`, `Snapshot.Text()`, pure-Go `RenderMarks` Set-of-Marks JPEG overlay renderer `<=1280px`, `Action`, `Hooks{OnStep, ShouldInterrupt}`, `ActResult`) and verify `go test -race ./...` passes with 100% coverage of tree formatting, SoM rendering, and batch interruption
- [ ] 1.3 Implement `cua/browser` on `github.com/chromedp/chromedp` + `cdproto` (`ModeManaged` persistent profile and `ModeAttach` via `DevToolsActivePort`/CDP URL, `Tabs`/`Open`/`Activate`/`Close`, `Accessibility.getFullAXTree` pruning to `@e1..@eN` with geometry, `Act` batch runner with event-driven `wait_settle` and no `time.Sleep`), tag `v0.1.0`, and verify headless Chromium tests pass in `<3m` CI

## 2. Ephemeral Multimodal `tools.Result.Blobs` in `duq`

- [ ] 2.1 Add `tools.Blob` and `Result.Blobs` in `internal/tools`, add `ToolBlob` + `repeated ToolBlob blobs = 4` to `duq.engine.v2.ToolResult` in `proto/duq/engine/v2/engine.proto`, regenerate `internal/gen`, and verify `buf lint proto`, `buf breaking`, and `internal/engine/remote` unit tests pass
- [ ] 2.2 Decode `*sdk.ImageContent` into `tools.Result.Blobs` in `internal/connectors/mcp`, emit `*mcp.ImageContent` in `internal/engine/mcpbridge` (keeping `Taken()` journal `ToolResponse` parts compact with `[image: <mime>, <bytes> bytes]`), and inject trailing `role: "user"` `image_url` data URIs for active-step tool images in `internal/engine/native`, verifying `Pipeline: MCP client, remote engine, mcpbridge, and native engine deliver tool result image blobs` passes under `go test -short -race ./...`

## 3. Symmetrical `nest` & `node` Browser Ports and Built-In Tools

- [ ] 3.1 Create `proto/duq/cua/v1/cua.proto` and add `BrowserTabs`, `BrowserSnapshot`, and `BrowserAct` RPCs to `proto/duq/node/v1/node.proto` and `proto/duq/nest/v1/nest.proto`; regenerate `internal/gen` and verify `buf lint proto` passes
- [ ] 3.2 Implement 3-method `nodes.Browser` (`internal/nodes`, `internal/nodes/nodestest`, `internal/nodes/link`, `pkg/node`, `pkg/node/local`) and 3-method `nest.Browser` (`internal/nest`, `internal/nest/nesttest`, `internal/nest/link`, `internal/nest/daemon`, `internal/nest/host`) backed by `github.com/duq-ecosystem/cua/browser`, verifying `Pipeline: Browser RPCs round-trip over node and nest reverse tunnels` and `Pipeline: Nest link and daemon serve BrowserTabs, BrowserSnapshot, and BrowserAct` pass
- [ ] 3.3 Implement `internal/cua/tools` (`browser_tabs`, `browser_snapshot`, `browser_act` with `Consequences: false`, unified `target` routing, and `vision=true` JPEG `tools.Blob` attachment), wire in `cmd/duq` and `cmd/duq-node`, update `.golangci.yaml`, `AGENTS.md`, and `docs/capabilities.md`, and verify `golangci-lint run`, `openspec validate --all --strict`, and `go test -short -race -count=1 ./...` pass

## Production verification

- [ ] Deploy to production (ensuring headless Chromium is present on the server host for `duq nest`), verify `browser_tabs`, `browser_snapshot` (text + `vision=true` Set-of-Marks), and `browser_act` on `target="nest"` and on a paired `duq-node` device (`laptop`/`pc`) via real Telegram (`A-13`), and archive the `browser` OpenSpec change
