## Context

`docs/architecture.md` (`Entities -> Connector`, `A-17`, `A-18`, `A-19`) states that outward Duq speaks two connector protocols and no other: MCP for tools that act at once and A2A for tasks handed to a system with its own agents whose outcome returns as an input of the journal. The protocol is a property of the connector stored with it—never a separate list or command the owner chooses between—and every tool call passes through `internal/approval` (`A-12`). Furthermore, `.golangci.yaml` enforces strict `depguard` boundaries (`A-3`), forbids opening network connections outside `outside.go`, forbids `time.Sleep`/`time.Ticker`/`time.Timer`, and caps port interfaces at 5 methods (`A-4`).

## Goals / Non-Goals

**Goals:**
- Use the official `github.com/a2aproject/a2a-go/v2` (`v2.9.0`) library (`a2a`, `a2aclient`, `a2aclient/agentcard`) over Duq's SSRF-guarded `http.RoundTripper`.
- Auto-detect A2A servers at `https://` addresses via `/.well-known/agent-card.json` (`supportedInterfaces` and top-level `url` cards), persist `transport = "a2a"` in `connectors.transport`, and preserve seamless fallback to MCP when an endpoint is not an A2A server.
- Support standard Duq bearer token and header authentication (`/key <connector> <key>` and `https://<host>#token=<token>`) with same-origin header isolation and response body size limits (`DUQ_CONNECTORS_BODY_LIMIT`).
- Offer `send_task`, `get_task`, and `cancel_task` through `Session.Tools` / `Session.Call` so `tool-discovery` and `internal/approval.Gate` (`asks`, `free`, `off`) govern delegated tasks identically to MCP tools.
- Stream background task updates (`SendStreamingMessage` and `SubscribeToTask`) without blocking Duq's model turn or polling (`A-18`), delivering `input-required`, `auth-required`, and terminal states (`completed`, `failed`, `canceled`, `rejected`) with accumulated artifacts through `connectors.Resources` (`a2a://tasks/updates`) into `Agent.Signal` (`kind: "signal"`, `said.Theirs`).
- Re-attach streams after a core restart via `ListTasks` (`submitted`, `working`) and `SubscribeToTask` on `Subscribe(ctx, "a2a://tasks/updates")`.

**Non-Goals:**
- No new Postgres table or SQL migration: `connectors.transport` is already `text NOT NULL`, and remote task lifecycle state lives in the remote A2A server's task store and Duq's append-only `events` journal.
- No polling timers or background poll loops (`A-18`).
- No separate chat commands or UI lists for A2A connectors.

## Decisions

### 1. Composing `connectors.Servers` adapter (`internal/connectors/a2a`)
- `a2a.New(transport http.RoundTripper, fallback connectors.Servers, limits Limits, log *slog.Logger)` validates `transport != nil` and wraps `fallback` (`*mcp.Client`).
- Routing in `Client.Open(ctx, s)`:
  - When `s.Package != nil || s.Transport == connectors.Stdio || s.Transport == connectors.SSE`, delegates immediately to `fallback.Open(ctx, s)`.
  - When `s.Transport == connectors.A2A`, resolves the A2A Agent Card and opens an A2A `Session` directly (never falling back to MCP). HTTP 401 and 403 map to `connectors.Failure{Refused: true, Cause: err}`.
  - When `s.Transport == connectors.StreamableHTTP`, probes for an A2A Agent Card first:
    - If a valid Agent Card is returned (`strings.TrimSpace(card.Name) != ""` and at least one compatible `JSONRPC` or `HTTP+JSON` interface on the same origin), opens an A2A `Session` (verifying credentials with a lightweight `ListTasks(PageSize: 1)` / `GetExtendedAgentCard` check when the card declares mandatory `SecurityRequirements` or `ExtendedAgentCard` so 401/403 is caught at connect time).
    - If the card probe returns 404 or non-AgentCard content, delegates to `fallback.Open(ctx, s)`.
    - If the card probe returns 401 or 403, tries `fallback.Open(ctx, s)` (so MCP servers behind gateways blocking `/.well-known` still connect); if `fallback.Open` also fails, returns `connectors.Failure{Refused: true, Cause: err}` so `Manager` initiates the standard key/sign-in flow.
- `Client.SignIn(ctx, s, fetch)` returns `connectors.Failure{Refused: true, Cause: connectors.ErrNoSignIn}` when `s.Transport == connectors.A2A`, and otherwise delegates to `fallback.SignIn(ctx, s, fetch)` (which itself yields `ErrNoSignIn` for non-OAuth endpoints, prompting `/key`).

### 2. Same-origin, bounded `http.RoundTripper` and Agent Card parsing
- Every request of an A2A session uses an `http.Client` without a fixed client-wide `Timeout` (so SSE streams are not killed at `DUQ_CONNECTORS_TIMEOUT`), backed by an `a2aRoundTripper` `http.RoundTripper` that:
  1. Verifies `req.URL.Scheme == origin.Scheme && req.URL.Host == origin.Host` before sending, refusing cross-origin redirects or cross-origin `SupportedInterfaces` URLs (`"the server sent Duq to another address: <host>"`) so `s.Headers` never leak to another host.
  2. Clones `req` and sets all `s.Headers`.
  3. Wraps non-`text/event-stream` response bodies in `connectors.Bounded(resp.Body, limits.Body)` so oversized responses fail with `connectors.TooLargeError`.
  4. Records outside exchanges, 401/403 refusals, and `TooLargeError` in a request-context note so `Failure` vs Duq's own `error` follows `connectors.Servers` contract.
- Agent Card parsing uses `agentcard.DefaultCardParser`, normalizing cards that specify a top-level `url` without `supportedInterfaces` to a `JSONRPC` interface. `a2aclient.NewFromCard` is built with `a2aclient.WithDefaultsDisabled()`, `a2aclient.WithJSONRPCTransport(httpClient)`, and `a2aclient.WithRESTTransport(httpClient)`.

### 3. Persisting discovered `a2a` transport via `connectors.Transported` (`A-4`)
- `internal/connectors` adds `Transported interface { Transport() string }` (1 method, `A-4`).
- `Manager.read` inspects `session.(connectors.Transported)` in the session it already opens to read tools (opening zero extra sessions). When a session reports `connectors.A2A` and `c.Transport != connectors.A2A`, `Manager` sets `c.Transport = connectors.A2A` before `store.Add` for a new connector and calls `decisions.SetAddress(ctx, c, c.URL, connectors.A2A)` for an already-kept connector (such as one connected after `/key` or `#token=`). `Session` also implements `connectors.Introduced`, returning `(card.Name, card.Name)`.

### 4. Non-blocking `send_task` and `a2a://tasks/updates` streaming (`A-18`)
- `Session.Tools` returns three definitions with strict JSON Schemas: `send_task`, `get_task`, and `cancel_task`. `send_task`'s description summarizes `card.Name`, `card.Description`, and `card.Skills`.
- In `send_task`:
  - Constructs `*a2a.Message` (`Role: a2a.MessageRoleUser`, `NewTextPart(prompt)`, optional `TaskID`, `ContextID`, `Metadata`).
  - When `!card.Capabilities.Streaming`, calls `client.SendMessage` within `limits.Timeout` and returns JSON `{task_id, context_id, state, text, artifacts}` (cut at `limits.Result` UTF-8 boundary if needed).
  - When `card.Capabilities.Streaming`, spawns a background reader on a child context of the session's lifetime context (`lifeCtx`) and waits (bounded by `callCtx` with `limits.Timeout`) for the first stream event:
    - Once the first event (`submitted`, `working`, or immediate terminal/`input-required`/`Message`) arrives, `send_task` returns that acknowledgement immediately to the model turn.
    - If the first event is non-terminal (`submitted` or `working`), the background goroutine continues consuming `TaskArtifactUpdateEvent` (accumulating chunks by `Artifact.ID` with `Append` semantics) and `TaskStatusUpdateEvent` / `Task` snapshots.
    - Whenever the background stream transitions to `input-required`, `auth-required`, `completed`, `failed`, `canceled`, or `rejected`, it appends an update item (`{seq, task_id, context_id, state, text, artifacts, timestamp}`) to the session's update queue and non-blockingly signals `"a2a://tasks/updates"` on `Updated()`.
- `Session` implements `connectors.Resources`:
  - `Resources` lists `a2a://tasks/updates` (`application/json`).
  - `ReadResource("a2a://tasks/updates")` atomically drains queued items into `{"items":[...]}` (returning `{"items":[]}` when empty, which `Manager.isEmptySignal` skips).
  - `Subscribe(ctx, "a2a://tasks/updates")` calls `ListTasks` for `TaskStateSubmitted` and `TaskStateWorking` (ignoring `a2a.ErrUnsupportedOperation` and `a2a.ErrMethodNotFound`) and starts background `SubscribeToTask` streams for any active tasks not already streamed in this session; if `SubscribeToTask` reports `ErrUnsupportedOperation` because a task finished in the meantime, one `GetTask` read captures and emits its final state.

## Risks / Trade-offs

- **[Gateways returning 403 on unknown `/.well-known` paths for MCP servers]** -> Mitigated by falling back to `mcp.Client.Open` when `s.Transport == StreamableHTTP` and `/.well-known/agent-card.json` returns 401/403, only reporting `Refused: true` if `mcp.Client.Open` also fails.
- **[Remote A2A servers without `ListTasks` across Duq restarts]** -> `a2a.ErrUnsupportedOperation` on `ListTasks` is gracefully ignored during `Subscribe`, while `get_task` remains callable by `task_id` recorded in Duq's `events` journal.
