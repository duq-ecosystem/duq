# Proposal

## Why

Before Duq connects to external MCP servers, memory, a task board or device actions, every tool invocation from every
engine (`native`, `claude`, `antigravity`) needs one safety fuse (`A-12`): a dedicated SOLID module behind interfaces
through which all tool calls pass without exception. Tools not marked as having consequences run freely so Duq keeps its
autonomy, while tools marked for approval pause for the owner's explicit confirmation in the chat without blocking a
connection, expiring on a timer or leaving forgotten active buttons in earlier chat history.

## What Changes

- A dedicated safety-gate package, `internal/approval`, wraps `tools.Provider` behind interfaces. Every tool call from
  every engine adapter passes through it; no package outside the composition root (`cmd/duq`) and the gate may call a
  tool adapter directly, enforced by `depguard` (`A-3`) and by unit tests.
- `internal/tools` gains the `Consequences` mark on `tools.Tool` and the contract and in-memory test package
  `internal/tools/toolstest`. Tools with `Consequences: false` pass through `internal/approval` and run immediately;
  tools with `Consequences: true` never run on the model's call and instead record a frozen approval request and show a
  confirmation card in the channel.
- All three engine adapters (`native`, `claude`, `antigravity`) and the gRPC bridge `internal/engine/remote` (`duq.engine.v1`)
  expose Duq's tools from `engine.Request` to the model while keeping every vendor built-in tool disabled. `claude` and
  `antigravity` serve the step's tools to their child CLI over a loopback HTTP MCP bridge inside `P-5` built on the
  official Go MCP SDK (`github.com/modelcontextprotocol/go-sdk/mcp`), forwarding every call over the gRPC stream to
  `P-1` and its `internal/approval` gate.
- `internal/dialog` adds OpenTelemetry GenAI tool-call and tool-result message parts so tool exchanges live in the
  journal and rebuild cleanly across sessions and engines.
- `internal/channel` adds a two-method `Approvals` interface (`SendApproval`, `ResolveApproval`) and carries button
  presses on `Inbound`; `internal/channel/telegram` sends formatted approval cards with `Approve` and `Reject` inline
  buttons, clears the buttons on resolution, and receives `callback_query` updates in private chats.
- `input.received` gains the kind `approval` for an owner's button press. Approving runs the exact frozen `(tool,
  arguments)` once, records `tool.executed` so a restart during the model's follow-up never runs the action twice, and
  lets the model answer from the outcome; rejecting runs nothing and tells the model the owner declined.
- If the owner sends a new chat message while an approval card is pending, the core clears the card's buttons, records
  it as `unanswered` without running the tool, and prefixes the new message for the model with a notice that the owner
  did not answer the confirmation prompt, leaving the model to judge from context whether the action is no longer needed
  or worth asking about again.
- `docs/capabilities.md` sets the approved order `34 owner-approval` → `35 external-connectors` →
  `36 long-term-memory` → `37 persona` → `38 task-tracker`.

## What is stored

- No table is added and none is changed. Every fact of a tool call and of an approval lives in the existing append-only
  table `events` (`A-6`):
  - `model.replied` holds any `tool_call` and `tool_call_response` parts of the step in its `message`.
  - `approval.requested` records a gated call (`id`, `channel`, `address`, `tool`, `description`, frozen `arguments`).
  - `approval.shown` records the channel's `message_id` once the card with buttons has been delivered, so an unsent card
    is delivered after a restart and never duplicated.
  - `input.received` of `"kind": "approval"` records the owner's button press (`approval_id`, `approved`), deduplicated
    by `origin` (`telegram:<update id>`).
  - `approval.decided` records the terminal status of a request (`approved`, `rejected`, or `unanswered`).
  - `tool.executed` records the outcome (`id`, `tool`, `content`, `is_error`) of running an approved call, so a crash
    after the side effect and before `model.replied` never re-executes the tool on restart.

## What is deliberately absent

- No separate `approvals` table in Postgres: the state of pending approvals is folded from `events` on startup, as the
  rest of the conversation state is (`A-6`).
- No timer, TTL or automatic expiration on a pending approval: while the chat is quiet, the card waits indefinitely and
  survives restarts.
- No bypass flag, "allow always" rule, regex command filter or policy DSL yet: `internal/approval` is the single safety
  module where richer rules can grow later, and today its rule is the boolean `Consequences` mark on `tools.Tool`.
- No external MCP client or built-in tool on production yet: external MCP servers connect in `35 external-connectors`
  directly into `cmd/duq` behind `internal/approval`.
- No auxiliary `cancel_approval` tool or standing list of old pending cards in the system prompt: a new message from the
  owner closes any unanswered card automatically, so old cards never accumulate.

## Capabilities

### New Capabilities

- `owner-approval`: single SOLID safety gate for all tool calls across all engines, frozen-argument confirmation cards
  in the chat, and unanswered-prompt handling when the conversation moves on.

### Modified Capabilities

- `architecture`: messages carry tool call and tool result parts; engines offer the request's tools through the core's
  gate while keeping built-in runtime tools disabled; `A-3` import rules enforce that tool calls go through
  `internal/approval`.
- `input-types`: `input.received` accepts the kind `approval` alongside `message` and `version`.
- `engine-native`: `native` sends the request's tools to the provider and runs tool calls through `Request.Tools` within
  a step, summing usage across rounds.
- `engine-claude`: `claude` exposes the request's tools to the kept CLI process through the loopback MCP bridge while
  keeping built-in CLI tools disabled.
- `telegram-text-turn`: built-in runtime tools remain disabled while Duq's gated tools are allowed; the Telegram channel
  receives private `callback_query` presses for approval cards alongside private messages.

## Impact

- New packages: `internal/approval`, `internal/tools/toolstest`, `internal/engine/mcpbridge`.
- Modified packages: `internal/tools`, `internal/dialog`, `internal/engine`, `internal/engine/native`,
  `internal/engine/claude`, `internal/engine/antigravity`, `internal/engine/remote`, `internal/channel`,
  `internal/channel/telegram`, `internal/agent`, `cmd/duq`.
- Modified protocol and configuration files: `proto/duq/engine/v1/engine.proto` (regenerated into `internal/gen`),
  `.golangci.yaml` (`depguard` rules for `internal/approval`, `internal/tools/toolstest`, `internal/engine/mcpbridge`,
  and `github.com/modelcontextprotocol/go-sdk`), `go.mod` (`github.com/modelcontextprotocol/go-sdk`).
- Modified docs: `docs/architecture.md` (`A-3`, `A-12`), `docs/capabilities.md` (orders 34–38), `AGENTS.md` (repository
  table entries for the new packages).
