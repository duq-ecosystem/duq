# isolated-agents Specification

## Purpose

Generic isolated agent execution inside Duq (`P-1`) on the native engine: Bearer-authenticated HTTP API (`/api/isolated/*`), per-agent and per-branch model/provider routing, isolated Postgres sessions, idempotency, client-defined tool capture, and usage accounting without access to the main agent's journal, identity, connectors, or nodes.

## ADDED Requirements

### Requirement: Isolated agent boundary and configuration
Duq SHALL support optional isolated agents configured via `DUQ_ISOLATED_AGENTS` inside `P-1` using `native.Engine`. Isolated agents SHALL NOT read or write the main agent's `events`, `users`, `channel_accounts`, `connectors`, or `nodes`.

#### Scenario: Empty configuration disables isolated routes
- **WHEN** `DUQ_ISOLATED_AGENTS` is empty
- **THEN** the core starts normally without mounting `/api/isolated/` routes

#### Scenario: Isolated agent and branch use separate native engines
- **WHEN** an isolated agent configures a default model and a branch with a different model and provider URL
- **THEN** requests without `branch` run on the default engine and requests with that `branch` run on the branch's engine with separate session state

### Requirement: Bearer authentication and secret management
`secrets` SHALL provide `IsolatedKey(agent)` (`isolated/<agent>`) and `IsolatedProvider(name)` (`isolated-provider/<name>`). All `/api/isolated/v1/*` endpoints SHALL require `Authorization: Bearer iso_<agent>_<secret>` verified in constant time against the stored SHA-256 hash. Query-string tokens SHALL be rejected with `401 unauthorized`. `GET /api/isolated/healthz` SHALL respond without authentication.

#### Scenario: Valid Bearer token is accepted and query token is rejected
- **WHEN** a client calls `GET /api/isolated/v1/health` with a valid Bearer token
- **THEN** the server responds `200`
- **WHEN** a client passes the token in the query string or omits the header
- **THEN** the server responds `401` with `error.code = "unauthorized"`

### Requirement: Turn execution, sessions, tools, and branches
`POST /api/isolated/v1/turns` SHALL execute a model turn with `request_id`, `deadline_ms >= 1`, `system`, `messages`, optional `session_id`, optional `branch`, and optional `tools`. Client tools SHALL be filtered by the agent's allowlist (`403 forbidden` if disallowed), and model tool calls SHALL be returned in `tool_calls` without executing side effects in `P-1`. `DELETE /api/isolated/v1/sessions/{id}` SHALL remove the session state for `(agent, branch, session_id)`.

#### Scenario: Turn with session continuity and allowlisted tool capture
- **WHEN** a client sends a turn with `session_id` and an allowlisted tool that the model calls
- **THEN** the response includes the tool call in `tool_calls`, persists the updated session messages, and returns `200`

#### Scenario: Disallowed tool or unknown branch is rejected
- **WHEN** a turn names an unknown `branch`
- **THEN** the server responds `400` with `error.code = "invalid_request"`
- **WHEN** a turn declares a tool outside the agent's allowlist
- **THEN** the server responds `403` with `error.code = "forbidden"`

### Requirement: Batch execution and idempotency
`POST /api/isolated/v1/turns/batch` SHALL run 1 to 64 turns concurrently with bounded concurrency and return per-turn results in request order. `(agent, request_id)` SHALL be idempotent in Postgres: completed `200` responses replay, concurrent duplicates return `409 in_flight`, and `5xx`/`504` failures are not cached.

#### Scenario: Idempotent replay and in-flight conflict
- **WHEN** a client repeats `POST /api/isolated/v1/turns` with the same `request_id` after a `200` response
- **THEN** the stored `200` response is returned without calling the model again
- **WHEN** two requests with the same `request_id` execute concurrently
- **THEN** the second receives `409` with `error.code = "in_flight"`

### Requirement: Deadlines, body limits, and request correlation
Exceeding `deadline_ms` SHALL return `504 deadline_exceeded`, and request bodies exceeding 1 MiB SHALL return `413 too_large`. `X-Request-Id` SHALL match `request_id` when both are provided and SHALL be returned in the response header.

#### Scenario: Oversized body and deadline timeout
- **WHEN** a request body exceeds 1 MiB
- **THEN** the server responds `413` with `error.code = "too_large"`
- **WHEN** a turn exceeds `deadline_ms`
- **THEN** the server responds `504` with `error.code = "deadline_exceeded"`

### Requirement: Usage reporting and CLI provisioning
`GET /api/isolated/v1/usage?hours=N` (`1 <= N <= 720`) SHALL return aggregated token counts and request latencies for the authenticated agent. `duq isolated key --agent <name>` SHALL generate a Bearer token, store its SHA-256 hash in `secrets`, and print the raw token once to stdout. `duq isolated provider --name <name>` SHALL read an API key from stdin and store it in `secrets`.

#### Scenario: CLI generates isolated agent key and stores only its hash
- **WHEN** `duq isolated key --agent demo` runs
- **THEN** stdout prints one `iso_demo_...` token and `secrets` stores its `sha256:<hex>` digest under `isolated/demo`
