# Tasks: node-transfer-resilience

- [x] 1. Extend `duq.nest.v1.NestService` with `ReadFile`, `WriteFile`, `StatPartial`, and `ListDir` reusing `duq.node.v1` messages and shared `pkg/node` / `pkg/node/local` handlers (including `FilesRoot` relative-path resolution for `ListDir` and `ExecCommand` workdir); implement `nest.Files` across `internal/nest`, `internal/nest/link`, `internal/nest/daemon`, `internal/nest/host`, and `internal/nest/nesttest`, and wire `"nest"` routing in `internal/nodes/link` and `cmd/duq`.
- [x] 2. Add event-driven `OnConnect` notifications on `internal/nodes/link` and `internal/nest/link` (`A-18`), implement reactive `TransferWaiting` (`"waiting"`) pause and auto-resume in `internal/nodes/manager`, update `internal/nodes/postgres` `ListRunningTransfers` to include `'waiting'`, and support canceling and inspecting `waiting` transfers.
- [x] 3. Add `ListNodeTransfers` and `CancelNodeTransfer` to `proto/duq/client/v1/client.proto`, `internal/client` (`NodeTransfers` option), and `cmd/duq` (`A-26`), and render active (`running` / `waiting`) and recent transfers with progress metrics and cancel buttons on `NodesScreen` in `web/src/NodesScreens.tsx` (`vitest`).
- [x] 4. Pass all TDD unit, contract, spec, and integration tests (`go test -race ./...`, `npm --prefix web test`), `buf lint` / `buf breaking`, `openspec validate --all --strict`, and `golangci-lint run`.

## Production verification

- [ ] 5. Deploy to production within the 3-minute CI/CD budget and verify universal node/`nest` transfers, reactive `waiting` auto-resume, and Mini App transfer management (`A-13`).
