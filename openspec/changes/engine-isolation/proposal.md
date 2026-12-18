## Why

The core starts the model runtime as its child and keeps the engine's key in a plain table. For the engines `claude`
and `antigravity` that child is a vendor's program, and it runs in the container that holds the agent, the database
address and, for `antigravity`, the whole environment of the core (`cmd.Env = append(os.Environ(), …)`). The project
owner decided: the cognitive loop and the model call stay in the core; the core holds no key; a vendor's runtime runs
in a container of its own; every key is kept by the gateway. This is the arrangement Anthropic's guide to a secure
deployment recommends (<https://code.claude.com/docs/en/agent-sdk/secure-deployment>: "The recommended approach is to
run a proxy outside the agent's security boundary that injects credentials into outgoing requests").

## What Changes

- The engine `native` stays in the core: the core's adapter makes each call to the model provider itself, but at the
  gateway's address and without a key. The gateway passes the request on to the provider with the kept key added,
  and passes the answer back as it arrives. The address is the adapter's ordinary configuration; nothing is
  intercepted.
- A new program `duq-engine`. As the service `engine` of the stack it runs the engine adapter of a vendor's runtime
  (`claude`, `antigravity`) and serves the engine port over gRPC to the core. The runtime's executable and the volume
  `engine-data` are mounted there, not into the core. The service is started only when the chosen engine has a
  runtime (the Compose profile `runtime`). It shares a network with the core only and reaches the internet; it has
  no route to Postgres, NATS or a port of the gateway.
- The core calls an engine with a runtime through that service and an engine without one in its own process. It
  starts no program and has no mount of a runtime.
- What a sign-in hands to Duq (the API key of `native`, the subscription token of `claude`) is kept in the store of
  secrets under `engine/<adapter name>`. The table `credentials` is dropped. `duq-engine` reads and writes its
  engine's one secret through a service of the gateway that the core cannot reach.
- **BREAKING** `duq login` becomes `duq-engine login`, one command for every engine, with the same flags, screens,
  texts and exit statuses.
- The Antigravity runtime is started with a clean environment, as the Claude runtime is.
- The version is raised with `gateway`; no second raise.

## What is stored

- The store of secrets gains the row `engine/<adapter name>` for an engine whose sign-in hands Duq a key or a token.
  It exists for the reason the table `credentials` existed, and is sealed.
- The table `credentials` is dropped with its rows: the owner installs anew and signs the engine in again.
- `.env` gains `COMPOSE_PROFILES` (`runtime` or empty), which the installer derives from the chosen engine.
- The volume `engine-data` keeps what it kept: the runtime's own files, among them the sign-in of Antigravity, which
  that runtime keeps by itself.

## What is deliberately absent

- No TLS and no authentication inside the stack: the Compose networks are the boundary, by the owner's decision. The
  core can use the provider's key through the gateway and cannot read it; the service that hands a secret out
  listens on a Unix socket in a volume the core does not have.
- No filter of what the service `engine` sends out: the keys are not there to protect, and the provider's runtime
  needs the internet.
- No move of the rows of `credentials` into the store.
- No time limit, retry, keep-alive setting or waiting for readiness on a call to the gateway or to the service
  `engine` beyond the engine adapter's own bound of a call that exists. A call to a service that is down fails at
  once.
- No pool of runtimes and no second engine at once.
- No change of what an adapter sends to its runtime or provider, of the model table, or of the sign-in screens.

## Capabilities

### New Capabilities

- `engine-isolation`: the core calls the provider through the gateway without a key; a vendor's runtime runs in its
  own container; the engine's secret is kept in the store.

### Modified Capabilities

- `architecture`: the sign-in command, where a sign-in is kept, the production scenario.
- `foundation`: the runtime is mounted into the service `engine`; the stack names its services.
- `install`: the installer signs the engine in by `duq-engine login` and writes the profile.
- `telegram-text-turn`: which program reads which engine variable.
- `engine-claude`, `engine-native`, `signin-terminal`, `signin-native-screens`, `signin-retry`: the sign-in command
  and the place of the kept secret are renamed.

## Impact

- New: `cmd/duq-engine` (run, `healthcheck`, `login`), `internal/engine/remote` (the gRPC client and server of the
  engine port and of its credentials), `internal/gateway/provider` (the pass-through to the model provider),
  `proto/duq/engine/v1/engine.proto`, `internal/migrations/0008_drop_credentials.sql`.
- Changed: `cmd/duq-gateway` (the provider's address, the credentials service), `cmd/duq` (the engine in its process
  or the remote one; no `login`), `internal/engine` (`Adapter.Runtime`, `Adapter.Authorize`),
  `internal/engine/native` (a call without a key), `internal/engine/antigravity` (clean environment),
  `internal/install`, `deploy/compose.yaml`, `deploy/.env.example`, `Dockerfile`, `proto/buf.gen.yaml`,
  `.golangci.yaml`, `docs/architecture.md`, `docs/capabilities.md`, `AGENTS.md`.
- Removed: `internal/credentials/postgres`, `cmd/duq/login.go`.
- Dependencies: `google.golang.org/grpc` (with its health service), the tool
  `google.golang.org/grpc/cmd/protoc-gen-go-grpc`; the pass-through is `net/http/httputil.ReverseProxy` of the
  standard library.
