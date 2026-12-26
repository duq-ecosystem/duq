## 1. Port additions, SDK dependency, and linter boundaries

- [x] 1.1 Add `github.com/a2aproject/a2a-go/v2` (`v2.9.0`) to `go.mod`, add `connectors.A2A = "a2a"` in `internal/connectors/connectors.go`, and add `connectors.Transported` (`Transport() string`) in `internal/connectors/ports.go`
- [x] 1.2 Configure strict `depguard` rules (`connectors-a2a`, `only-connectors-a2a`, `duq`, `unnamed`) in `.golangci.yaml`

## 2. Outbound A2A connector adapter (`internal/connectors/a2a`)

- [x] 2.1 Implement Agent Card discovery (`/.well-known/agent-card.json` with subpath-to-origin 404 fallback, `supportedInterfaces` and top-level `url` card support, same-origin `http.RoundTripper` header attachment, `connectors.Bounded` body limit, HTTP 401/403 `Refused` mapping, and transparent fallback to MCP `connectors.Servers`)
- [x] 2.2 Implement A2A `Session` (`Tools`, `Call`, `Introduction`, `Transport`, `Resources` with `a2a://tasks/updates`): `send_task` (unary `SendMessage` and non-blocking `SendStreamingMessage` returning on initial acknowledgement), `get_task`, `cancel_task`, background artifact/status stream accumulation, and `Subscribe` active-task recovery via `ListTasks` + `SubscribeToTask`
- [x] 2.3 Cover all `internal/connectors/a2a` behaviours with in-memory unit tests (`a2asrv.NewHandler` + custom `http.RoundTripper`, `testing/synctest`, zero network sockets, zero sleeps)

## 3. Connector manager transport persistence and composition root wiring

- [x] 3.1 Update `internal/connectors/manager` (`lists.go`, `manager.go`, `introduced.go`, `catalogue.go`) to persist discovered `connectors.A2A` via `SetAddress`, accept `a2a` remotes, and cover manager + watcher signal flows (`input-required`, `completed`, restart `Subscribe`) with unit tests
- [x] 3.2 Wire `internal/connectors/a2a` around `internal/connectors/mcp` in `cmd/duq/core.go` and verify `openspec validate --all --strict`, `golangci-lint run`, and `go test -short -race -count=1 ./...`

## Production verification

- [ ] Verify PR CI completes under three minutes with all checks and SonarQube Cloud Quality Gate green, merges to `master`, deploys to production, and verifies connecting and delegating a live task to `duq-swarm` end-to-end before archiving `delegated-tasks`
