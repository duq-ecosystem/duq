# Design

## Context

See `proposal.md` for motivation and scope. Today `internal/tools` declares `Tool{Name, Description, InputSchema}`,
`Result{Content, IsError}` and `Provider{List, Call}` with no callers or implementations. `engine.Request` carries no
tools; `native`, `claude` and `antigravity` reject every tool attempt; `proto/duq/engine/v1/engine.proto` has a
server-streaming `Step(StepRequest) returns (stream StepResponse)` protected by `buf breaking` (`FILE` level); and
`internal/channel/telegram` polls only `"message"` updates.

## Goals / Non-Goals

**Goals:**
- One SOLID package `internal/approval` behind small interfaces (`≤ 5` methods, `A-4`) through which 100% of tool calls
  from all three engines pass, mechanically enforced by `depguard` (`A-3`) and contract tests.
- Identical behaviour across `native`, `claude` (in `P-5`) and `antigravity` (in `P-5`) with zero new network ports
  between `P-1` and `P-5` (`A-5`, `A-8`) and full `buf breaking` compatibility (`A-16`).
- Durable, timer-free approval lifecycle folded purely from `events` (`A-6`), surviving restarts at any point without
  double-executing an approved tool or leaving stale active buttons in earlier chat history.

**Non-Goals:**
- Connecting external MCP servers (`35 external-connectors`), adding built-in host tools, or adding policy DSLs beyond
  the `Consequences` mark on `tools.Tool`.

## Decisions

### D-1. `internal/tools`, `internal/tools/toolstest`, and `internal/approval` (SOLID Decorator Gate)

1. **`internal/tools`** adds `Consequences bool` to `Tool`: `false` means the tool runs freely; `true` means it requires
   the owner's explicit confirmation before execution. `Provider` keeps its two methods (`List`, `Call`).
2. **`internal/tools/toolstest`** provides:
   - `Run(t *testing.T, newProvider func(*testing.T) tools.Provider)` — contract suite for any `tools.Provider`.
   - `Memory` — an in-memory `tools.Provider` for unit tests that records every `Call(name, arguments)` invocation so
     tests assert exact call counts (`0` on gated/rejected/unanswered calls, `1` with frozen arguments on approved
     calls).
3. **`internal/approval`** is a standalone package importing only the standard library and `internal/tools`. It owns
   every safety check between an engine's tool request and the underlying `tools.Provider`:
   - `Pending` holds a frozen call: `ID string`, `Tool string`, `Description string`, `Arguments json.RawMessage`.
   - `Recorder` is a one-method interface implemented by the turn runner:
     ```go
     type Recorder interface {
         Record(ctx context.Context, p Pending) error
     }
     ```
   - `Gate` wraps an underlying `tools.Provider` (which may be `nil`, treated as offering zero tools):
     - `NewGate(inner tools.Provider) *Gate` constructs the gate for the core.
     - `ForTurn(rec Recorder, nextID func() string) tools.Provider` returns a per-step `tools.Provider` view handed to
       `engine.Request.Tools`. Its `List(ctx)` delegates to `inner.List(ctx)`. Its `Call(ctx, name, arguments)`:
       1. Looks up `name` in `inner.List(ctx)`. If absent, returns
          `tools.Result{Content: fmt.Sprintf("unknown tool %q", name), IsError: true}` without calling `inner.Call`.
       2. Normalises `arguments` (empty/nil becomes `{}`; invalid JSON returns an `IsError: true` result without calling
          `inner.Call`).
       3. If `!tool.Consequences`, delegates directly to `inner.Call(ctx, name, arguments)`.
       4. If `tool.Consequences`, **never calls `inner.Call`**: allocates `id := nextID()`, invokes
          `rec.Record(ctx, Pending{ID: id, Tool: name, Description: tool.Description, Arguments: compactArgs})`, and
          returns `tools.Result{Content: "Confirmation requested from the owner in the chat; the action has not run yet."}`
          (`IsError: false`) so every engine cleanly closes its `tool_use → tool_result` pair without stalling on a
          timeout.
     - `ExecuteApproved(ctx context.Context, p Pending) (tools.Result, error)` is the **only** entry point that runs a
       `Consequences: true` tool: it calls `inner.Call(ctx, p.Tool, p.Arguments)` using the frozen `Pending` value
       folded from `approval.requested` in the journal.
4. **Mechanical bypass prevention (`A-3` in `.golangci.yaml`):**
   - `internal/agent` holds `*approval.Gate`, never a raw `tools.Provider` field (`agent.New` takes `gate *approval.Gate`;
     `nil` is treated as `approval.NewGate(nil)` so existing call sites/tests without tools need no dummy).
   - `internal/engine` and its adapters (`native`, `claude`, `antigravity`, `remote`, `mcpbridge`) receive only the
     per-step `tools.Provider` returned by `gate.ForTurn(...)` in `engine.Request.Tools`.
   - `.golangci.yaml` `depguard` allows `internal/tools/<adapter>` packages (starting with `35 external-connectors`)
     only in `cmd/duq` and `test/integration`, and `internal/tools/toolstest` only in `*_test.go`.

Rejected: blocking inside `Call` until the owner clicks a button in Telegram. That hits `DUQ_ENGINE_TIMEOUT` (600 s) and
vendor CLI MCP tool timeouts while the owner is away, breaks SSE connections, and duplicates cards across restarts.

### D-2. Message Parts for Tool Exchanges (`internal/dialog`, `A-19`)

Following OpenTelemetry GenAI semantic conventions (`A-19`), `internal/dialog` extends `PartType` and `Part`:
```go
const (
    Text         PartType = "text"
    Reasoning    PartType = "reasoning"
    ToolCall     PartType = "tool_call"
    ToolResponse PartType = "tool_call_response"
)

type Part struct {
    Type      PartType        `json:"type"`
    Content   string          `json:"content,omitempty"`
    ID        string          `json:"id,omitempty"`
    Name      string          `json:"name,omitempty"`
    Arguments json.RawMessage `json:"arguments,omitempty"`
    IsError   bool            `json:"is_error,omitempty"`
}
```
- `Message.Text()` continues to concatenate only `Part.Type == Text`, so channel delivery and silence detection work
  unchanged.
- `engine.Prompt` (used when rebuilding a fresh session on `claude` or `antigravity`) formats `tool_call` and
  `tool_call_response` parts inside `<conversation_history>` alongside text so a rebuilt runtime session retains what
  tools ran and returned.

### D-3. Uniform Tool Execution Across All Three Engines and `remote` gRPC

`engine.Request` adds `Tools tools.Provider` (optional; `nil` in `compact` and `claude.check`).

1. **`internal/engine/native`**:
   - When `req.Tools != nil`, calls `req.Tools.List(ctx)`. If non-empty, includes `tools: [{type:"function",
     function:{name, description, parameters}}]` in `completionRequest`.
   - Converts `ToolCall` / `ToolResponse` parts in `req.Messages` into OpenAI-compatible assistant `tool_calls` and
     `role: "tool"` messages when replaying history, while keeping text-only requests byte-identical to today so
     `prompt-cache` scenarios remain unchanged.
   - `readStream` accumulates `delta.tool_calls` by `index` (`id`, `function.name`, `function.arguments`).
   - When `finish_reason == "tool_calls"`:
     - If no tools were offered, fails with `errToolRejected` as today.
     - Otherwise runs each tool call in order through `req.Tools.Call(ctx, name, args)`, records `dialog.ToolCall` and
       `dialog.ToolResponse` parts for `Reply.Message`, appends the assistant `tool_calls` message and `role: "tool"`
       result messages to the step's conversation slice, adds the round's `Usage`, and loops to the next
       `POST <URL>/chat/completions` within the step's `Timeout` until `finish_reason == "stop"`.

2. **`proto/duq/engine/v1/engine.proto` and `internal/engine/remote` (`buf breaking` clean)**:
   - Existing `rpc Step(StepRequest) returns (stream StepResponse)` and its message fields remain untouched so `buf
     breaking` (`FILE`) passes cleanly.
   - `Part` gains optional fields `string id = 3; string name = 4; bytes arguments = 5; bool is_error = 6;`.
   - Adds `message Tool { string name = 1; string description = 2; bytes input_schema = 3; }`,
     `message ToolCall { string id = 1; string name = 2; bytes arguments = 3; }`,
     `message ToolResult { string id = 1; string content = 2; bool is_error = 3; }`, and bidirectional
     `rpc Run(stream RunRequest) returns (stream RunResponse)`:
     - `RunRequest` (`oneof event`): `RunStart start = 1` (`StepRequest` fields + `repeated Tool tools`) or
       `ToolResult tool_result = 2`.
     - `RunResponse` (`oneof event`): `Message watched = 1`, `ToolCall tool_call = 2`, `Reply reply = 3`, or
       `Failure failure = 4`.
   - `remote.Client.Step` uses `Run`: sends `RunStart` (listing tools from `req.Tools` when non-nil), handles
     `ToolCall` frames by calling `req.Tools.Call` on `P-1` and sending back `ToolResult`, forwards `Watched` to
     `req.Watch`, and returns on `Reply` or `Failure`. `remote.Server` implements both `Run` and legacy `Step`.

3. **`internal/engine/mcpbridge`, `internal/engine/claude`, and `internal/engine/antigravity`**:
   - **`internal/engine/mcpbridge`** uses the official Go MCP SDK (`github.com/modelcontextprotocol/go-sdk/mcp`, `A-19`)
     to expose a `Bridge` wrapping a mutable current-step `tools.Provider` and recording the step's `dialog.Part`
     (`ToolCall` + `ToolResponse`) trace:
     - `Handler()` returns an `http.Handler` (`mcp.NewStreamableHTTPHandler` checked by a random per-bridge `Bearer`
       token header) so unit tests exercise `tools/list` and `tools/call` via `httptest.NewRecorder` with **no network
       listener** (`AGENTS.md` unit-test boundary).
     - `Listen()` binds `127.0.0.1:0` inside `P-5` only when a live child CLI (`claude` or `antigravity`) is started
       with tools, and stays up for the life of the kept CLI process so the MCP URL never changes between turns (keeping
       the `claude -p` process and prompt cache intact). Before each prompt, `SetStep(req.Tools)` swaps the active step
       provider and collects the step's tool parts.
   - **`internal/engine/claude`**:
     - Keeps `--tools ""` and `--strict-mcp-config` so all built-in Claude Code tools stay disabled.
     - When `req.Tools` offers at least one tool, passes `--mcp-config <json>` pointing to the bridge's loopback URL
       under server name `duq` with its `Authorization` header, plus `--allowedTools mcp__duq__*` so the CLI calls the
       bridge without terminal permission prompts.
     - In `claude.call`, `block.Type == "tool_use"` with `strings.HasPrefix(block.Name, "mcp__duq__")` is allowed to
       complete through the bridge, whereas any other `tool_use` still fails with `errToolRejected` and stops the
       process. Recorded `ToolCall` / `ToolResponse` parts from the bridge are prepended before the final `Text` part in
       `Reply.Message`.
   - **`internal/engine/antigravity`**:
     - Keeps `tools: []` in `duq.md` so all built-in Antigravity tools stay disabled.
     - When `req.Tools` offers tools, passes the bridge's `acp.McpServer` (`Http: &acp.McpServerHttpInline{Name: "duq",
       Url: ..., Headers: ...}`) in `NewSession` / `LoadSession` (and `inheritMcp: true` with `mcpServers` in `duq.md`).
     - In `RequestPermission`, approves (`allow_once`) only tool calls originating from the `duq` MCP server and
       continues rejecting (`reject_once`) every built-in runtime tool. Recorded tool parts from the bridge are included
       in `Reply.Message`.

### D-4. Channel `Approvals` Interface and Telegram Inline Cards (`internal/channel`, `internal/channel/telegram`)

To honour `A-4` (`≤ 5` methods per interface, enforced by `interfacebloat: max: 5` where `channel.Channel` already has 4
methods) and Interface Segregation, `internal/channel` declares `Approvals` alongside `Channel`. Every approval
interaction in `internal/agent` goes strictly through `channel.Approvals` on the owner's configured `defaultChannel`
(`a.defaultChannel` and `a.address`, resolved at `Start` just like version greetings) — never mentioning Telegram and
never falling back silently: `Agent.Start` checks `_, ok := a.channels[a.defaultChannel].(channel.Approvals)` and fails
fast with `"the default channel %s does not support approvals"` if not implemented. `internal/channel` adds:
```go
type ApprovalStatus string

const (
    ApprovalApproved   ApprovalStatus = "approved"
    ApprovalRejected   ApprovalStatus = "rejected"
    ApprovalUnanswered ApprovalStatus = "unanswered"
)

type ApprovalCard struct {
    ID          string
    Tool        string
    Description string
    Arguments   string
}

type ApprovalPress struct {
    ID       string
    Approved bool
}

type Approvals interface {
    SendApproval(ctx context.Context, address string, card ApprovalCard) (messageID string, err error)
    ResolveApproval(ctx context.Context, address, messageID string, status ApprovalStatus) error
}
```
And `Inbound` gains `Approval *ApprovalPress` (`nil` for text messages).

In **`internal/channel/telegram`**:
- `Receive` polls `AllowedUpdates: []string{"message", "callback_query"}`.
- `SendApproval` sends a message via `bot.SendMessage` to `chatID` formatted with the approval card text (bold tool
  name, optional description line, fenced JSON arguments block) and an `InlineKeyboardMarkup` of one row with two
  buttons:
  - `Approve` → `callback_data: "ap:" + card.ID + ":1"`
  - `Reject` → `callback_data: "ap:" + card.ID + ":0"`
  With `card.ID` shaped `<turnSeq>-<index>` (e.g. `42-1`), `callback_data` is under 24 bytes (well within Telegram's
  64-byte limit). Returns `strconv.Itoa(sent.MessageID)`.
- `ResolveApproval` calls `bot.EditMessageReplyMarkup` with an empty inline keyboard (and appends/updates or clears
  cleanly; specifically `editMessageText` or `editMessageReplyMarkup` — `editMessageText` replacing the card with the
  original card text plus a final status line `Approved`, `Rejected`, or `Not answered` and no `ReplyMarkup`, ignoring
  Telegram's `"message is not modified"` error for idempotency on restarts).
- When `take` receives `u.CallbackQuery`:
  - Ignores queries without a private `Message` or without `From` or whose `Data` does not match `ap:<id>:(1|0)`,
    answering unknown callback queries so the client spinner does not hang.
  - Hands `channel.Inbound{ID: strconv.Itoa(u.UpdateID), Sender: fromID, Address: chatID, Approval: &ApprovalPress{ID:
    id, Approved: data == "1"}}` to `accept`.
  - Only after `accept` returns `nil`, calls `bot.AnswerCallbackQuery` and advances `offset = u.UpdateID + 1`.

### D-5. Journal Event Lifecycle and Unanswered-Card Rule (`internal/agent`)

All state is folded from `events` in `state.fold` (`A-6`):

1. **New event types and input kind**:
   - `kindApproval kind = "approval"` on `inputData`, which adds `ApprovalID string` (`json:"approval_id,omitempty"`)
     and `Approved bool` (`json:"approved,omitempty"`).
   - `approval.requested`: `{id, channel, address, tool, description, arguments}` (turn = `t.seq`).
   - `approval.shown`: `{id, message_id}` (turn = `t.seq`).
   - `approval.decided`: `{id, status}` where `status` is `"approved"`, `"rejected"`, or `"unanswered"` (turn = `t.seq`
     of the deciding turn).
   - `tool.executed`: `{id, tool, content, is_error}` (turn = `t.seq` of the approving turn).

2. **Accepting an approval button press (`accept`)**:
   - When `m.Approval != nil`, `accept` resolves `m.Sender` via `a.identity.Resolve`.
   - If `!known || !user.Owner`: returns `nil` without sending `stranger` (a callback query is not a chat text) and
     **without appending anything to the journal**.
   - If the sender is the owner: appends `input.received` with `origin: ch.Name() + ":" + m.ID`, `Kind: kindApproval`,
     `ApprovalID: m.Approval.ID`, `Approved: m.Approval.Approved`.

3. **Recording and showing cards (always in `defaultChannel`)**:
   - During `step`, `gate.ForTurn` records any gated calls in slice order with IDs `<t.seq>-1`, `<t.seq>-2`, ...
   - When `engine.Step` succeeds, `step` appends `model.replied`, each `approval.requested` (with `Channel:
     a.defaultChannel, Address: a.address`, regardless of which channel or signal started the turn), and `turn.finished`
     in one atomic `journal.Append` batch! Thus a turn that failed or was interrupted before `turn.finished` leaves zero
     dangling approval requests.
   - A turn remains in `state.open` until both its answer is delivered/withheld AND every `approval.requested` of that
     turn has either `approval.shown` or `approval.decided`. In `deliver`, after sending/withholding the text answer on
     `t.input.Channel`, the agent sends cards for any unshown open approvals of the turn through `channel.Approvals` on
     `a.defaultChannel` (`a.address`) and appends `approval.shown` after each send.

4. **Running an `approval` turn (`kindApproval`)**:
   - Looks up `t.input.ApprovalID` in `state.pendingApprovals`.
   - If not found (already `approved`, `rejected`, `unanswered`, or unknown): if `!t.started`, appends `turn.started`
     and `turn.finished` (no engine call, no tool call), and `deliver` closes it with `answer.withheld`.
   - If open and `t.input.Approved == true`:
     1. If not yet decided on restart, calls `ResolveApproval(..., ApprovalApproved)` (when `messageID != ""`) and
        appends `approval.decided` (`"approved"`).
     2. If `tool.executed` is not yet recorded for this turn, calls `a.gate.ExecuteApproved(ctx, pending)` with the
        frozen `(tool, arguments)` and appends `tool.executed`. (On a restart after `tool.executed`, skips execution and
        reads the stored `Result` from `state`!)
     3. Synthesises the turn's prompt message for the model:
        `[approved tool <tool> (<arguments>): executed]\n<result content>` (marked `[error]` when `is_error`), runs the
        standard model call + draft streaming + compaction check, and delivers the model's answer (or `NO_REPLY`).
   - If open and `t.input.Approved == false`:
     1. Never calls `ExecuteApproved`. Calls `ResolveApproval(..., ApprovalRejected)` and appends `approval.decided`
        (`"rejected"`).
     2. Runs the model call with `[rejected tool <tool> (<arguments>): the owner declined this action]` so Duq can
        acknowledge or stay silent (`NO_REPLY`).

5. **Running a new owner `message` turn while approvals are pending**:
   - Before `turn.started` / `engine.Step`, for every still-open approval in `state.pendingApprovals` (in journal order):
     1. Never calls `ExecuteApproved`.
     2. If `messageID != ""`, calls `ResolveApproval(..., ApprovalUnanswered)`.
     3. Appends `approval.decided` (`"status": "unanswered"`) on `t.seq`, remembering those unanswered approvals on `t`
        in `state.fold` so a restart before `turn.finished` preserves the exact same prefix lines.
   - `t.seen()` prepends one line per unanswered approval closed by `t`:
     `[unanswered approval for <tool> (<arguments>): the owner sent a new message without answering the confirmation prompt; the action did not run]`
     above any `[command /<name>]` line and the owner's message text.
   - `internal/agent/system.md` is updated to replace `"You have no tools yet"` with accurate tool and approval rules:
     use only the tools offered in the call (if none are offered, say so when one is needed); when a tool asks for the
     owner's confirmation, a card with buttons is sent to the chat and the action waits; when a message is preceded by
     `[unanswered approval for ...]`, the owner wrote without answering that card and the action did not run — judge
     from the context of the owner's message whether it is no longer needed or worth reminding and asking again.

## Risks / Trade-offs

- [Core crashes right after `ExecuteApproved` ran a destructive side effect and before `tool.executed` is written] →
  `tool.executed` is appended immediately after `ExecuteApproved` returns, before the slow model call (`engine.Step`),
  shrinking the window to a single local Postgres insert; crashes during the model call or answer delivery never re-run
  the tool.
- [Owner double-taps `Approve` or taps an old card whose buttons failed to clear on a transient client glitch] →
   Telegram delivers two distinct `update_id` callbacks, both serialized in journal order; the first decides the approval
  and the second sees it already decided and exits immediately with zero tool calls and `answer.withheld`.
- [Vendor CLI (`claude` or `antigravity`) restarts its session after compaction or failure] → `mcpbridge` lives on a
  fixed loopback port per `Engine` instance and `engine.Prompt` includes tool calls and responses in
  `<conversation_history>`, so session rebuilds keep full context.
