## Context

After `gateway` the core still builds the engine adapter (`cmd/duq/core.go`), starts the runtime as a child and keeps
the engine's key in the plain table `credentials`. The engine port (`internal/engine`) is one method, `Step`, with a
callback `Watch` that reports what the model writes while it answers (`live-answer`), and a `Credentials` port of
three methods. The bus (`internal/bus`) carries a request and one reply; it has no stream.

## Goals / Non-Goals

**Goals:** no engine key and no vendor's program in the core's container; one way to call the model, through the
gateway; adapters unchanged in what they send.

**Non-Goals:** the node (`node-link`); a sandbox of tools; a filter of the runtime's network.

## Decisions

### D-1. The engine port over gRPC

`proto/duq/engine/v1/engine.proto` declares two services.

`EngineService.Step(StepRequest) returns (stream StepResponse)`: `StepRequest` carries every field of `engine.Request` except
`Watch`; each `StepResponse` is one of `watched` (a `dialog.Message` handed to `Watch`), `reply` (every field of
`engine.Reply`; the last event of a successful call) or `failure` (the last event of a failed call: `kind`, one of
`SIGNED_OUT`, `NO_TEXT`, `CUT_OFF`, `REFUSED`, `TIMEOUT`, `NO_USAGE`, `OTHER`, and `text`, the error's text).

`CredentialsService.Load`, `Save`, `Remove`: the three methods of `engine.Credentials`, for the one secret of the engine the
gateway is configured with; a request names no engine.

`internal/engine/remote` holds both sides. `remote.Client` implements `engine.Engine` on a `grpc.ClientConn`: it
calls `Watch` for each `watched`, returns the `reply`, and for a `failure` returns an error whose text is `text` and
which `errors.Is` reports as the port's error of that kind (`OTHER` matches none). A cancelled context cancels the
call. `remote.Server` serves `EngineService` from any `engine.Engine` by the reverse mapping. `remote.Credentials` and
`remote.CredentialsServer` do the same for `engine.Credentials`. Connections use
`grpc.WithTransportCredentials(insecure.NewCredentials())`.

Rejected: the bus. A stream of replies on NATS needs a protocol of its own (order, end, cancellation) that gRPC
already is. Rejected: gRPC status codes for the port's errors: seven kinds do not map one to one, and a transport
failure must stay distinguishable from the adapter's.

### D-2. Which process runs an adapter

`engine.Adapter` gains `Runtime bool`: true for an adapter that starts a vendor's program (`claude`, `antigravity`),
false for `native`. The installer's `noRuntime` rule reads this field instead of `Setup.Install`.

### D-3. The gateway serves the model

The gateway reads `DUQ_GATEWAY_GRPC_ADDR` (compose: `:9090`), `DUQ_ENGINE`, `DUQ_ENGINE_URL`, `DUQ_ENGINE_TIMEOUT`
and `DUQ_ENGINE_RUNTIME_ADDR` (compose: `engine:9091`) and serves `EngineService` and `CredentialsService` on that address. For
`Runtime` false it builds the adapter with `engine.Config.Credentials` on the store (the row `engine/<name>`) and
serves it. For `Runtime` true it serves a `remote.Client` connected to `DUQ_ENGINE_RUNTIME_ADDR`: the events pass
through. The connection is made on the first call; a service that is down fails the call with gRPC's `Unavailable`,
which becomes a failed turn.

### D-4. The service `engine`

`cmd/duq-engine` reads `DUQ_ENGINE`, `DUQ_ENGINE_COMMAND`, `DUQ_ENGINE_DIR`, `DUQ_ENGINE_TIMEOUT`,
`DUQ_ENGINE_GRPC_ADDR` (compose: `:9091`) and `DUQ_GATEWAY_ADDR` (compose: `gateway:9090`), builds the adapter with
`engine.Config.Credentials` on `remote.Credentials`, and serves `EngineService` and gRPC's health service
(`google.golang.org/grpc/health`). It refuses an adapter whose `Runtime` is false with
`duq-engine: DUQ_ENGINE: the engine <name> has no runtime`. `duq-engine healthcheck` asks the health service at
`DUQ_ENGINE_GRPC_ADDR`.

In `deploy/compose.yaml` the service `engine` runs the core's image with `entrypoint: ["duq-engine"]`, has the
runtime's mount and the volume `engine-data` that the service `duq` loses, `profiles: ["runtime"]`, `depends_on`
`gateway` healthy, and the one network `engine`. The service `gateway` is on `default` and `engine`. The service
`duq` gains `depends_on: engine: {condition: service_healthy, required: false}`, so that with the profile the core
starts after the runtime's service. `.env.example` gains `COMPOSE_PROFILES=`; the installer writes `runtime` when the
chosen adapter's `Runtime` is true and an empty value otherwise.

### D-5. The core calls the gateway

The core reads `DUQ_GATEWAY_ADDR` and builds `remote.Client` on it. It reads no `DUQ_ENGINE*`, imports no engine
adapter and no registry of them, and has no command `login`.

### D-6. The sign-in commands

`cmd/duq/login.go` moves to both programs with the adapter's sign-in unchanged. `duq-gateway login` and
`duq-gateway login --status` serve an adapter whose `Runtime` is false, with the store as its credentials; for
another adapter they end with `duq-gateway: DUQ_ENGINE: the engine <name> is signed in by duq-engine login` (status 2
for `--status`). `duq-engine login` and `duq-engine login --status` serve an adapter whose `Runtime` is true, with
`remote.Credentials`. The installer runs the status and the sign-in in the service `gateway` or `engine` by the
chosen adapter's `Runtime`; `docker compose run engine …` starts the gateway first by `depends_on`.

### D-7. The secrets move by a migration

`0008_seal_credentials.go` is a goose Go migration (`goose.NewGoMigration`, registered with
`goose.WithGoMigrations`): in one transaction it reads every row of `credentials`, writes it into `secrets` as
`engine/<engine>` sealed by the store's sealing, and drops `credentials`. `migrations.Up` takes the sealing function
from its caller, the gateway.

### D-8. The Antigravity runtime gets a clean environment

`internal/engine/antigravity` sets `cmd.Env` to exactly `HOME`, `AGY_CLI_FORCE_FILE_TOKEN_STORAGE` and
`AGY_CLI_AUTO_COMPACT_OVERRIDE`, without `os.Environ()`.

### D-9. Import rules

`.golangci.yaml`: `internal/engine/registry` is imported by `cmd/duq-gateway`, `cmd/duq-engine` and
`internal/install` only; `cmd/duq` imports `internal/engine/remote` and no adapter.

## Risks / Trade-offs

- [The Antigravity CLI may need a variable the clean environment lacks] → verified on production with the engine
  `antigravity` (task 4.3); a variable it needs is added by name to D-8.
- [The service `engine` can reach every port of the gateway] → it can ask for its own engine's secret and call its
  own engine; it has no route to Postgres, NATS or the core.
- [One more hop for a subscription engine] → the gateway copies events; no state is added.
