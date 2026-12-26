## Why

Duq connects outward to tools that act at once over MCP, yet cannot delegate long-running multi-agent work—such as autonomous coding, research, or trading swarms (`duq-swarm`)—to an external agent system over the Agent2Agent (A2A) protocol (`A-17`, `A-19`) and receive `input-required` questions or final outcomes asynchronously in the append-only journal (`A-7`) without polling (`A-18`).

## What Changes

- Add official A2A Go SDK dependency `github.com/a2aproject/a2a-go/v2` (`v2.9.0`) (`A-19`).
- Add transport constant `connectors.A2A = "a2a"` (`internal/connectors/connectors.go`) and single-method optional session capability `connectors.Transported` (`Transport() string`, `internal/connectors/ports.go`, `A-4`).
- Update `internal/connectors/manager` (`lists.go`, `manager.go`, `introduced.go`, `catalogue.go`) so that when a session reports `Transport() == connectors.A2A`, the connector is persisted with `transport = "a2a"` in the existing `connectors` table (`SetAddress`), introduced by its Agent Card name, watched for task update signals, and accepted from catalog/registry entries.
- Add outbound adapter `internal/connectors/a2a` implementing `connectors.Servers`, `connectors.Session`, `connectors.Introduced`, `connectors.Transported`, and `connectors.Resources` over the SSRF-guarded `http.RoundTripper` from `cmd/duq/outside.go` (`A-2`, `A-3`):
  - **Protocol detection and Agent Card discovery**: Delegates package (`s.Package != nil`), `stdio`, and `sse` servers directly to the MCP `connectors.Servers` adapter. For `a2a` and `streamable-http` addresses, resolves the Agent Card at `<s.URL>/.well-known/agent-card.json` (falling back to origin `/.well-known/agent-card.json` when `s.URL` has a non-root path and answers 404), supporting `supportedInterfaces` and top-level `url` Agent Cards and same-origin `s.Headers` (`Authorization: Bearer ...`). HTTP 401/403 answers return `connectors.Failure{Refused: true}` so `/key` and `https://<host>#token=<token>` work identically to MCP; non-A2A `streamable-http` endpoints transparently fall back to MCP.
  - **Gated delegation tools (`A-12`)**: Exposes `send_task` (`prompt` required; optional `task_id`, `context_id`, `metadata`), `get_task` (`task_id` required), and `cancel_task` (`task_id` required), enriched with the remote agent's description and skills so `tool-discovery` searches match them and every call passes `internal/approval.Gate` (`asks`, `free`, `off`).
  - **Non-blocking streaming and event-driven outcomes (`A-18`, `A-7`)**: When `Capabilities.Streaming` is true, `send_task` starts `SendStreamingMessage` on a session-scoped context, returns as soon as the remote agent acknowledges the task (`submitted` or `working`) or yields an immediate response, and drains subsequent `TaskArtifactUpdateEvent` and `TaskStatusUpdateEvent` items in the background. Transitions to `input-required`, `auth-required`, `completed`, `failed`, `canceled`, or `rejected` enqueue compact JSON items on resource `a2a://tasks/updates` and notify `Updated()`, driving `Manager.runWatcher` -> `Agent.Signal` (`kind: "signal"` with `said.Theirs` framing) with zero polling.
  - **Restart recovery (`Subscribe`)**: When `Subscribe(ctx, "a2a://tasks/updates")` runs (including on core startup), queries `ListTasks` for `submitted` and `working` tasks (ignoring `a2a.ErrUnsupportedOperation` / `a2a.ErrMethodNotFound`) and attaches background `SubscribeToTask` (`tasks/resubscribe`) streams (falling back to one `GetTask` read if a task finished right before resubscription).
- Wire `internal/connectors/a2a` around `internal/connectors/mcp` in `cmd/duq/core.go` and enforce strict `depguard` rules (`connectors-a2a`, `only-connectors-a2a`, `duq`, `unnamed`) in `.golangci.yaml`.
- Stored state: reuses the existing Postgres tables `connectors` (`transport = 'a2a'`), `connector_tools` (`asks`/`free`/`off` tool decisions), `secrets` (`connector/<id>` sealed headers/tokens), and `events` (`input.received` `kind: "signal"` and tool execution history). No new SQL table, no migration, and no `.env.example` variable are added.
- Deliberately absent: no polling loop (`A-18`), no separate `/a2a` command or second connector list (`Entities -> Connector`), no unauthenticated cross-origin header forwarding, and no inbound A2A server endpoint on `duq`.

## Capabilities

### New Capabilities
- `delegated-tasks`: Connecting A2A agent systems behind the unified connector list, delegating, inspecting, and canceling tasks under owner approval (`A-12`), and receiving streamed `input-required` prompts and final task outcomes in the journal without polling (`A-17`, `A-18`, `A-19`).

### Modified Capabilities
- `external-connectors`: A connector connected at an `https://` address whose server presents a valid A2A Agent Card is kept with transport `a2a`, and `internal/connectors/a2a` joins the outbound connector adapters imported only by `cmd/duq`.

## Impact

- `go.mod`, `go.sum` (`github.com/a2aproject/a2a-go/v2 v2.9.0`)
- `internal/connectors/connectors.go`, `internal/connectors/ports.go`
- `internal/connectors/a2a/`
- `internal/connectors/manager/catalogue.go`, `internal/connectors/manager/introduced.go`, `internal/connectors/manager/lists.go`, `internal/connectors/manager/manager.go`
- `cmd/duq/core.go`
- `.golangci.yaml`
