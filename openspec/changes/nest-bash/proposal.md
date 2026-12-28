# Proposal: nest-bash

## Why

`duq` (`P-1`) runs sandboxed inside its Docker Compose container and cannot inspect its own server's state (host memory, disk, systemd units, Docker containers, logs) or run host shell commands, even though every installation already runs `duq nest` (`P-8`) on the server host connected over an authenticated loopback reverse tunnel (`DUQ_NEST_ADDR` / `DUQ_NEST_KEY`).

## What Changes

- Extend `duq.nest.v1.NestService` (`proto/duq/nest/v1/nest.proto`) and the `nest.Nest` port (`internal/nest`) with `ExecCommand` (`ExecRequest` / `ExecResult`).
- Implement `ExecCommand` across `internal/nest/link`, `internal/nest/daemon`, and `internal/nest/host` (`Installation.Exec` running `bash -c` with fallback to `sh -c`, defaulting `workdir` to the installation directory, enforcing `60s` default / `600s` maximum timeout, `64 KiB` stdout/stderr bounds, and process-group termination on cancellation or timeout).
- Expose the built-in `bash` tool (`Consequences: false`, direct execution like `node_exec`) in `internal/nest/tools` and wire it into `cmd/duq` so every Duq installation can inspect and manage its own server host out of the box.

## Impact

- Modified spec: `openspec/specs/nest/spec.md`
- Touched packages: `proto/duq/nest/v1`, `internal/gen/duq/nest/v1`, `internal/nest`, `internal/nest/nesttest`, `internal/nest/link`, `internal/nest/daemon`, `internal/nest/host`, `internal/nest/tools`, `cmd/duq`, `.golangci.yaml`, `AGENTS.md`, `docs/architecture.md`
