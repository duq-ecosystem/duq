## 1. Proto & Nest Port

- [x] 1.1 Add `bool background = 5` to `duq.nest.v1.ExecCommandRequest`, regenerate protobuf stubs, and extend `nest.ExecRequest`, `internal/nest/nesttest`, and `internal/nest/link` to forward `Background`.

## 2. Tunnel-Drop Resilience & Host Hardening

- [x] 2.1 Update `internal/nest/daemon` so in-flight `ExecCommand` executions survive reverse-tunnel disconnects while honoring explicit caller RPC cancellation on an open tunnel and daemon shutdown cancellation.
- [x] 2.2 Update `internal/nest/host` and `cmd/duq` to sanitize child environments (stripping `DUQ_*` and `COMPOSE_*`, ensuring safe non-interactive defaults), support detached `Background` execution (`Setsid: true`), and preserve head+tail output within `64 KiB`.
- [x] 2.3 Expose `background` on `internal/nest/tools.Bash` and verify all unit, contract, spec, and lint checks pass.
