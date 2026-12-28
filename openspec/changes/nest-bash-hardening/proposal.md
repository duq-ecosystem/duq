## Why

The initial `nest-bash` implementation lets Duq run synchronous shell commands on its own server host via `duq nest`, but leaves three operational limitations:
1. `Installation.Exec` leaves `cmd.Env` unset, inheriting `duq-nest.service`'s `EnvironmentFile` (`DUQ_*` secrets such as `DUQ_STORE_KEY`, `DUQ_NEST_KEY`, `DUQ_POSTGRES_PASSWORD`, plus `COMPOSE_*` project variables that pollute `docker compose` invocations in other project directories).
2. `daemon.ExecCommand` binds execution strictly to the gRPC reverse-tunnel call context (`ctx`), so restarting `duq` from `bash` drops the tunnel and immediately `SIGKILL`s the running command's process group, and there is no first-class detached `background` mode.
3. `boundedStream` keeps only the first `64 KiB` of stdout/stderr, discarding the tail where command summaries and error diagnostics appear.

## What Changes

- Sanitize the child environment in `internal/nest/host` (`CleanEnviron` / `Installation.ExecWithEnv`, wired from `cmd/duq`'s `p.environ`): strip all `DUQ_*` and `COMPOSE_*` variables and ensure non-interactive defaults (`PATH`, `HOME`, `TERM=dumb`, `GIT_TERMINAL_PROMPT=0`, `SYSTEMD_PAGER=`, `PAGER=cat`).
- Harden `internal/nest/daemon` so active `ExecCommand` calls survive a reverse-tunnel disconnect (such as `duqcore` restarting mid-command) under the daemon's run context and command timeout, while still killing the process group when the caller explicitly cancels an RPC on an open tunnel or when `duq nest` stops.
- Add `background` (`bool`) to `duq.nest.v1.ExecCommandRequest`, `nest.ExecRequest`, `Installation.Exec` / `ExecWithEnv`, and the built-in `bash` tool schema to launch detached host processes (`Setsid: true`, `/dev/null` stdio, asynchronous reaping) and return `started background pid=<pid>` immediately.
- Upgrade `boundedStream` in `internal/nest/host` to preserve both the head and tail within `64 KiB` (`~32 KiB` head + `... [truncated N bytes] ...` marker + `~32 KiB` tail) whenever stdout or stderr exceeds `64 KiB`.

## Capabilities

### Modified Capabilities
- `nest`: Sanitize host `bash` environment, survive reverse-tunnel drops on core restarts, support detached `background` execution, and retain head+tail output within `64 KiB`.

## Impact

- `proto/duq/nest/v1/nest.proto` & generated stubs (`internal/gen/duq/nest/v1/*`, `web/src/gen/duq/nest/v1/nest_pb.ts`)
- `internal/nest`, `internal/nest/nesttest`, `internal/nest/link`, `internal/nest/daemon`, `internal/nest/host`, `internal/nest/tools`
- `cmd/duq/{outside.go,nest.go}`
