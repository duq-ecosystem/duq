## 1. Architecture & Docs
- [ ] 1.1 Update `A-21` in `docs/architecture.md` and `task-tracker` status in `docs/capabilities.md`.

## 2. Connectors: Universal MCP Resources & Subscriptions (TDD)
- [ ] 2.1 Add `Resources` port interface and types to `internal/connectors/ports.go` (≤ 5 methods).
- [ ] 2.2 Write failing `go-sdk` in-memory transport tests in `internal/connectors/mcp` for `Resources`, `ReadResource`, `Subscribe`, `Unsubscribe`, and `Updated()`, then implement them in `internal/connectors/mcp/client.go`.
- [ ] 2.3 Write failing unit tests in `internal/connectors/manager` for subscribe on open/reconnect, read-on-notification without polling, and signal emission, then implement in `internal/connectors/manager`.

## 3. Agent: `kindSignal` Input & Wiring (TDD)
- [ ] 3.1 Write failing unit tests in `internal/agent` for `kindSignal` (`input.received`, `Origin` deduplication, `said.Theirs` framing in `messageSeen()`, `chosen-silence`, and `A-12` approval gating).
- [ ] 3.2 Implement `kindSignal` in `internal/agent/events.go`, `internal/agent/context.go`, and `internal/agent/system.md`, and wire the signal sink in `cmd/duq`.

## 4. Verification & Production Test
- [ ] 4.1 Run `go build ./...`, `go vet ./...`, `golangci-lint run`, `go test -race ./...`, and `openspec validate --all --strict`.
- [ ] 4.2 Merge, deploy to production, connect `duq` to `duq-hub` `/mcp` with its `duq` key, and verify end-to-end wake-up from a board change.
