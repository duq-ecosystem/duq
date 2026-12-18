## Why

The core starts the model runtime as its child. For the engines `claude` and `antigravity` that child is a vendor's
program, and it runs in the container that holds the agent, the database address and, for `antigravity`, the whole
environment of the core (`cmd.Env = append(os.Environ(), …)`). The project owner decided that a vendor's runtime runs
in a container of its own that reaches only the gateway and the internet, and that the model is always called through
the gateway, which holds the engine's key. After the change `gateway` this removes the last key from the core.

## What Changes

- A new program `duq-engine`, the service `engine` of the stack: it runs the engine adapter of a vendor's runtime
  (`claude`, `antigravity`) and serves the engine port over gRPC. The runtime's executable and the volume
  `engine-data` are mounted there, not into the core. The service is on the network `engine` with the gateway only;
  it does not reach Postgres, NATS or the core. It is started only when the chosen engine has a runtime (the Compose
  profile `runtime`).
- The gateway serves the engine port to the core over gRPC. For an engine without a runtime (`native`) it runs the
  adapter in its own process and calls the model provider itself. For an engine with a runtime it passes the call to
  the service `engine`.
- The core calls the model through the gateway only: it builds no engine adapter, starts no child and reads no
  variable of an engine.
- What a sign-in hands to Duq (the API key of `native`, the subscription token of `claude`) is kept in the store of
  secrets under `engine/<adapter name>`. The table `credentials` is removed; a migration seals its rows into the
  store. `duq-engine` reads and writes its engine's one secret through the gateway.
- **BREAKING** `duq login` is gone. An engine without a runtime is signed in by `duq-gateway login`, an engine with a
  runtime by `duq-engine login`; flags, screens, texts and exit statuses are those of `duq login`.
- The Antigravity runtime is started with a clean environment, as the Claude runtime is.
- The version is raised with `gateway`; no second raise.

## What is stored

- The store of secrets gains the row `engine/<adapter name>` for an engine whose sign-in hands Duq a key or a token.
  It exists for the reason the table `credentials` existed, and is sealed.
- The table `credentials` is dropped by the migration that moves its rows.
- `.env` gains `COMPOSE_PROFILES` (`runtime` or empty), which the installer derives from the chosen engine.
- The volume `engine-data` keeps what it kept: the runtime's own files, among them the sign-in of Antigravity, which
  that runtime keeps by itself.

## What is deliberately absent

- No TLS and no authentication on gRPC inside the stack: the Compose networks are the boundary, by the owner's
  decision. The core can reach the gateway's credentials service; nothing in the core calls it.
- No egress filter of the service `engine`: it reaches the internet as the provider's runtime needs.
- No time limit, retry, keep-alive setting or waiting for readiness on a gRPC call beyond the engine adapter's own
  bound of a call that exists. A call to a service that is down fails at once.
- No pool of runtimes and no second engine at once.
- No passing of a secret in a model call: the runtime's container asks for its own secret.
- No change of what an adapter sends to its runtime or provider, of the model table, or of the sign-in screens.

## Capabilities

### New Capabilities

- `engine-isolation`: the model is called through the gateway; a vendor's runtime runs in its own container; the
  engine's secret is kept in the store.

### Modified Capabilities

- `architecture`: the sign-in commands, where a sign-in is kept, the production scenario.
- `foundation`: the runtime is mounted into the service `engine`; the stack names its services.
- `install`: the installer signs the engine in by the command of its kind and writes the profile.
- `telegram-text-turn`: the core reads no engine variable.
- `engine-claude`, `engine-native`, `signin-terminal`, `signin-native-screens`, `signin-retry`: the sign-in command
  and the place of the kept secret are renamed.

## Impact

- New: `cmd/duq-engine` (run, `healthcheck`, `login`), `internal/engine/remote` (the gRPC client and server of the
  engine port and of its credentials), `proto/duq/engine/v1/engine.proto`,
  `internal/migrations/0008_seal_credentials.go`.
- Changed: `cmd/duq-gateway` (the gRPC listener, the engine, `login`), `cmd/duq` (the remote engine; no `login`, no
  adapter), `internal/engine` (`Adapter.Runtime`), `internal/engine/antigravity` (clean environment),
  `internal/migrations` (`Up` takes the sealing), `internal/install`, `deploy/compose.yaml`, `deploy/.env.example`,
  `Dockerfile`, `proto/buf.gen.yaml`, `.golangci.yaml`, `docs/architecture.md`, `docs/capabilities.md`, `AGENTS.md`.
- Removed: `internal/credentials/postgres`, `cmd/duq/login.go`.
- Dependencies: `google.golang.org/grpc` (with its health service), and the tool
  `google.golang.org/grpc/cmd/protoc-gen-go-grpc`.
