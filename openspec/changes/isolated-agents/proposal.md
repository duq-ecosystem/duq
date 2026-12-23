# Change: Isolated agents on native engine

## Why

External systems need to run isolated AI agents inside Duq (`P-1`) using the native engine without sharing the main agent's conversation journal (`events`), owner identity, connected MCP servers, or paired nodes, while reusing Duq's existing HTTPS listener, secrets store, and Postgres database.

## What Changes

- Add `internal/isolated` with the pure isolated-agent application logic: session management, per-agent/per-branch native engine routing, allowlisted client tool capture, idempotency, batch execution, and usage reporting.
- Add `internal/isolated/postgres` for Postgres persistence of isolated sessions, idempotency records, and usage aggregates (`0012_isolated.sql`).
- Add `internal/isolated/httpapi` serving `/api/isolated/healthz` and `/api/isolated/v1/*` on the existing core HTTPS listener (`clientMux`), authenticated via constant-time SHA-256 verification of `Authorization: Bearer` tokens stored in `secrets`.
- Add `secrets.IsolatedKey` and `secrets.IsolatedProvider` secret constructors and `duq isolated` CLI subcommands (`key`, `provider`) in `cmd/duq`.
- Add optional `DUQ_ISOLATED_AGENTS` configuration to `deploy/.env.example`, `deploy/compose.yaml`, and `cmd/duq`.

## Impact

- Affected specs: `isolated-agents` (new).
- Affected code: `internal/isolated`, `internal/isolated/postgres`, `internal/isolated/httpapi`, `internal/secrets`, `internal/migrations`, `cmd/duq`, `deploy`, `.golangci.yaml`, `docs/architecture.md`, `AGENTS.md`.
- Main agent (`internal/agent`) and its tables (`events`, `users`, `channel_accounts`, `connectors`, `nodes`) remain untouched.
