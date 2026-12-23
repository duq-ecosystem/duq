# Design: Isolated agents on native engine

## Architecture

- Isolated agents run inside `P-1` (`duq`) without adding new containers or processes (`A-24`).
- `internal/isolated` is a pure application package (`A-2`, `A-3`) that depends only on `internal/engine`, `internal/dialog`, `internal/tools`, `internal/toolschema`, and the Go standard library. It has no access to `internal/agent`, `internal/journal`, `internal/identity`, `internal/connectors`, or `internal/nodes`.
- Each configured isolated agent (and optional branch) gets its own `*native.Engine` instance constructed in `cmd/duq` via `native.New(adapter.Config{...})` using the shared `p.open.transport` and credentials from `secrets.Engine("native")` or `secrets.IsolatedProvider(provider)`.
- Routes `/api/isolated/healthz` and `/api/isolated/v1/*` are mounted on `clientMux` (`s.clientHTTP`, `certmagic` TLS) when `DUQ_ISOLATED_AGENTS` is non-empty.

## Data Model (`0012_isolated.sql`)

- `isolated_sessions (agent, branch, session_id, messages, tokens_in, updated_at)` — bounded sliding window of conversation messages keyed by `(agent, branch, session_id)`.
- `isolated_idempotency (agent, request_id, status, response, created_at, expires_at)` — caches completed `200` responses by `(agent, request_id)`; concurrent in-flight requests return `409 in_flight`; transient errors (`5xx`, `504`) release the claim so retries execute fresh.
- `isolated_usage (id, agent, branch, model, input_tokens, output_tokens, cache_read_tokens, latency_ms, created_at)` — stores token and latency metrics for `GET /api/isolated/v1/usage?hours=N`.

## Security & Isolation

- Client authentication uses `Authorization: Bearer iso_<agent>_<secret>`. Query-string tokens are rejected (`401`). The token's SHA-256 hex digest is compared in constant time against `secrets.IsolatedKey(agent)`.
- Request bodies are bounded to 1 MiB (`http.MaxBytesReader`), returning `413 too_large` on overflow.
- Client-supplied tools in `POST /api/isolated/v1/turns` are filtered against the agent's configured allowlist (`403 forbidden` for disallowed tools). Tool calls made by the model are captured and returned in `tool_calls` without executing anything in `P-1`.
