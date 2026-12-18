## Why

The core starts the model runtime as its child. For the engines `claude` and `antigravity` that child is a vendor's
program, and it runs in the container that holds the agent, the database address, the key of the store of secrets
and, for `antigravity`, the whole environment of the core (`cmd.Env = append(os.Environ(), …)`). The project owner
decided: Duq is one process that keeps its own keys; a vendor's runtime is somebody else's program, so it runs in a
container of its own, apart from the database, the bus and every key of Duq, and keeps its own sign-in there.

## What Changes

- A new command `duq engine`. As the service `engine` of the stack it runs the engine adapter of a vendor's runtime
  (`claude`, `antigravity`) and serves the engine port over gRPC to the core. The runtime's executable and the volume
  `engine-data` are mounted there, not into the core. The service is started only when the chosen engine has a
  runtime (the Compose profile `runtime`). It is given no database address and no key of Duq, and it is on a network
  of its own with the core: it has no route to Postgres or NATS.
- The core calls an engine with a runtime through that service. It starts no program and has no mount of a runtime.
- The engine `native` is unchanged: the core calls the model provider itself, with its key from the store of secrets.
- The sign-in of a runtime is the runtime's own and stays in its volume: `duq login` for an engine with a runtime
  runs in the container of the service `engine`, and the subscription token of `claude` is kept in a file of the
  volume `engine-data`, not in the database. `duq login` for `native` runs in the core's container as today.
- The Antigravity runtime is started with a clean environment, as the Claude runtime is.
- The version is raised to `0.0.0.1`, as a fix of defects of `0.0.0.0`, once for the four changes `secrets`,
  `engine-isolation`, `node-link` and `input-types`, by `input-types`.

## What is stored

- The file `<DUQ_ENGINE_DIR>/credential` in the volume `engine-data`, mode 0600: the subscription token of `claude`.
  It exists because the Claude CLI is given its token at every start; it is the runtime's secret, not Duq's, so it
  lies beside the runtime's other files and not in the database (the owner's decision). The row `engine/claude` of
  `secrets` is no longer written.
- `.env` gains `COMPOSE_PROFILES` (`runtime` or empty), which the installer derives from the chosen engine.
- The volume `engine-data` keeps what it kept: the runtime's own files, among them the sign-in of Antigravity.

## What is deliberately absent

- No second program: `duq engine` is a command of `duq`, in the image the stack already has.
- No TLS and no authentication between the core and the service `engine`: the Compose network is the boundary.
- No filter of what the service `engine` sends out: Duq's keys are not there, and the runtime needs the internet.
- No time limit, retry, keep-alive setting or waiting for readiness on a call to the service `engine` beyond the
  engine adapter's own bound of a call that exists. A call to a service that is down fails at once.
- No pool of runtimes and no second engine at once.
- No change of what an adapter sends to its runtime or provider, of the model table, or of the sign-in screens.

## Capabilities

### New Capabilities

- `engine-isolation`: a vendor's runtime runs in its own container, reached by the core through the engine port, and
  keeps its sign-in there.

### Modified Capabilities

- `architecture`: where a sign-in is kept; the production scenario.
- `foundation`: the runtime is mounted into the service `engine`; the stack names its services.
- `install`: the installer signs the engine in in the engine's container and writes the profile.
- `telegram-text-turn`: which program reads which engine variable.
- `engine-claude`: the token is kept in the runtime's volume.

## Impact

- New: `cmd/duq/engine.go` (the command `engine` and `engine healthcheck`), `internal/engine/remote` (the gRPC client
  and server of the engine port), `internal/credentials/file`, `proto/duq/engine/v1/engine.proto`.
- Changed: `cmd/duq` (the engine in its process or the remote one; the credentials of `login` by the adapter's
  kind), `internal/engine` (`Adapter.Runtime`), `internal/engine/antigravity` (clean environment),
  `internal/install`, `deploy/compose.yaml`, `deploy/.env.example`, `proto/buf.gen.yaml`, `.golangci.yaml`,
  `docs/architecture.md`, `docs/capabilities.md`, `AGENTS.md`.
- Dependencies: `google.golang.org/grpc` (with its health service), the tool
  `google.golang.org/grpc/cmd/protoc-gen-go-grpc`.
