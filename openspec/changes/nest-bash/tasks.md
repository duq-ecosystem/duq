# Tasks: nest-bash

## Implementation

- [x] Add `ExecCommand` RPC and messages to `proto/duq/nest/v1/nest.proto` and regenerate `internal/gen/duq/nest/v1` with `buf`
- [x] Extend `nest.Nest` (`internal/nest`) and `internal/nest/nesttest` (`Contract` and `Memory`) with `ExecCommand` (`ExecRequest`, `ExecResult`)
- [x] Implement `ExecCommand` over the reverse tunnel in `internal/nest/link`, `internal/nest/daemon`, and bounded `bash -c` host execution with process-group cleanup in `internal/nest/host`
- [x] Add `internal/nest/tools` (`Bash` tool with `Consequences: false`), wire `nestExec` and `bash` in `cmd/duq`, and update `.golangci.yaml`, `AGENTS.md`, and `docs/architecture.md`

## Production verification

- [ ] Deploy to production (`duqcore` and host `duq-nest.service`) and verify live `bash` execution on the server host over the reverse tunnel
