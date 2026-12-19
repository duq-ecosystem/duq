# Tasks

Every task that writes code goes by the cycle of `AGENTS.md`, one scenario at a time: one test, seen to fail for the
reason expected, then only the code that makes it pass. A task names its scenarios; it is done when its command is
green. The unit tests follow the rule of `test-pyramid`.

## 1. Tools port, message parts, and the `internal/approval` safety gate

- [x] 1.1 `internal/tools` and `internal/tools/toolstest` (D-1): add `Consequences bool` to `tools.Tool`; implement the
      contract test suite `toolstest.Run` and the recording in-memory provider `toolstest.Memory`. Verified by
      `go test -short -race -count=1 ./internal/tools/...`
- [x] 1.2 `internal/approval` (D-1): implement `Pending`, `Recorder`, `Gate`, `ForTurn`, and `ExecuteApproved` behind
      `tools.Provider`, covering `Pipeline: A tool without consequences runs freely through the gate`,
      `Pipeline: A tool with consequences never bypasses the gate`, and
      `Pipeline: An unknown tool is refused without calling the provider` (asserting zero calls to the underlying
      provider whenever a call is gated, unknown, or malformed, and exact frozen-argument execution on
      `ExecuteApproved`). Verified by `go test -short -race -count=1 ./internal/approval/`
- [x] 1.3 `internal/dialog` (D-2): add `ToolCall` and `ToolResponse` part types and JSON fields (`id`, `name`,
      `arguments`, `is_error`), keeping `Message.Text()` text-only, covering
      `Pipeline: Message parts carry tool calls and tool responses`. Verified by
      `go test -short -race -count=1 ./internal/dialog/`

## 2. Channel `Approvals` interface and Telegram inline confirmation cards

- [x] 2.1 `internal/channel` and `internal/channel/telegram` (D-4): add `ApprovalCard`, `ApprovalStatus`,
      `ApprovalPress`, `Approvals`, and `Inbound.Approval`; poll `"callback_query"` alongside `"message"`, format and
      send inline `Approve`/`Reject` cards, acknowledge callbacks after `accept`, and clear buttons idempotently on
      `ResolveApproval`, covering
      `Pipeline: Telegram channel sends an approval card, receives the button callback and clears the buttons`. Verified
      by `go test -short -race -count=1 ./internal/channel/...`

## 3. Engine tool loop, gRPC `Run` stream, and loopback MCP bridge

- [x] 3.1 `internal/engine`, `proto/duq/engine/v1/engine.proto`, `internal/gen`, and `internal/engine/remote` (D-2,
      D-3): add `Tools tools.Provider` to `engine.Request`, update `engine.Prompt` history formatting for tool parts,
      add bidirectional `Run` RPC and tool messages without breaking `Step`, regenerate Protobuf code, and implement
      bidirectional tool forwarding in `remote.Client` and `remote.Server`, covering
      `Pipeline: Remote engine forwards tool listings and tool calls over gRPC`. Verified by
      `go tool -modfile=tools/deps/go.mod buf lint proto`, `go tool -modfile=tools/deps/go.mod buf breaking proto --against .git#branch=master`,
      and `go test -short -race -count=1 ./internal/engine ./internal/engine/remote`
- [x] 3.2 `internal/engine/native` (D-3): send function definitions when `Request.Tools` offers tools, replay tool parts
      in history without altering text-only prompt prefixes, parse streamed `delta.tool_calls`, loop `Request.Tools.Call`
      until `stop`, sum usage across rounds, and record tool parts in `Reply.Message`, covering
      `Pipeline: Native engine executes tool calls through the request's provider and sums usage`. Verified by
      `go test -short -race -count=1 ./internal/engine/native/`
- [x] 3.3 `internal/engine/mcpbridge`, `internal/engine/claude`, and `internal/engine/antigravity` (D-3): add
      `github.com/modelcontextprotocol/go-sdk`, implement the bearer-authenticated `mcpbridge.Bridge` (unit-tested via
      `httptest.NewRecorder` without opening a socket), wire the kept loopback bridge into `claude` (`--mcp-config`,
      `--allowedTools mcp__duq__*`, keeping `--tools ""`) and `antigravity` (`McpServers` and `RequestPermission`
      allowing only `duq` MCP calls while rejecting built-in tools), covering
      `Pipeline: Claude CLI arguments allow only Duq's loopback MCP server when tools are present`. Verified by
      `go test -short -race -count=1 ./internal/engine/mcpbridge/... ./internal/engine/claude/... ./internal/engine/antigravity/...`

## 4. Agent approval lifecycle, wiring, linter rules, and documentation

- [x] 4.1 `internal/agent` and `cmd/duq` (D-5): wire `*approval.Gate` into `agent.New` and `cmd/duq` (storing no raw
      `tools.Provider` in `Agent`), fold and emit `approval.requested`, `approval.shown`, `approval.decided`,
      `tool.executed`, and `input.received` of kind `approval`, update `system.md`, enforce `defaultChannel`
      `channel.Approvals` check at `Start` and route all cards strictly through `channel.Approvals` on `defaultChannel`,
      and cover all scenarios of `owner-approval` and `input-types`
      (`Pipeline: Start fails when the default channel does not implement approvals`,
      `Pipeline: A gated tool turn records the request and delivers the card in the default channel`,
      `Pipeline: An unsent confirmation card is sent after a restart`,
      `Pipeline: A pending approval never expires over time` with `testing/synctest`,
      `Pipeline: Pressing Approve executes the frozen arguments and answers`,
      `Pipeline: A restart after tool execution does not run the tool twice`,
      `Pipeline: Pressing Reject clears the card and never runs the tool`,
      `Pipeline: A second button press on a decided approval does nothing`,
      `Pipeline: A stranger's button press is refused before the journal`,
      `Pipeline: Sending a new message clears the old card and tells the model the owner did not answer`,
      `Pipeline: Pressing Approve on a card closed by a later message never runs the tool`, and
      `Pipeline: An approval press is recorded with its kind`). Verified by
      `go test -short -race -count=1 ./internal/agent/ ./cmd/duq/`
- [x] 4.2 `.golangci.yaml`, `docs/architecture.md`, `docs/capabilities.md`, and `AGENTS.md` (D-1): update `depguard`
      import boundaries (`A-3`) for `internal/approval`, `internal/tools/toolstest`, `internal/engine/mcpbridge`, and
      `github.com/modelcontextprotocol/go-sdk`; update capability orders `34 owner-approval` through `38 task-tracker`
      and repository documentation. Verified by `go tool -modfile=tools/deps/go.mod golangci-lint run` and
      `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict`

## 5. Checks and production verification

- [x] 5.1 Full verification suite green: `go build ./...`, `go tool -modfile=tools/deps/go.mod golangci-lint run`,
      `go tool -modfile=tools/deps/go.mod buf lint proto`, `go tool -modfile=tools/deps/go.mod govulncheck ./...`,
      `go tool -modfile=tools/gitleaks/go.mod gitleaks git .`, image build, `go test -race -count=1 -p 1 ./...`, and
      `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict`
- [x] 5.2 Pull request opened, CI green on head commit, merged by rebase into `master`, deployed to production
- [x] 5.3 Production verification on `claude` (`0065b37`): core, runtime and node healthy, `login --status` exit 0,
      Telegram long polling (`message` + `callback_query`) running cleanly with zero errors; live chat button click
      follows with the first connected MCP tool in `35 external-connectors`

## Workflow follow-up

- Archive `owner-approval` with `openspec-archive-change` once production verification is complete (live external MCP
  tool click in Telegram follows immediately in `35 external-connectors`).
