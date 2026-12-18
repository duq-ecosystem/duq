## Context

After `secrets` the core builds the engine adapter (`cmd/duq/core.go`), starts the runtime as a child and keeps the
engine's secret in the store. The engine port (`internal/engine`) is one method, `Step`, with a callback `Watch`
that reports what the model writes while it answers (`live-answer`), and a `Credentials` port of three methods. The
bus (`internal/bus`) has no stream.

## Goals / Non-Goals

**Goals:** no vendor's program in the core's container; nothing of Duq in the runtime's container; the adapters
unchanged in what they send; the cognitive loop and the model call of `native` stay in the core.

**Non-Goals:** the node (`node-link`); a sandbox of tools; a filter of the runtime's network.

## Decisions

### D-1. Which process runs an adapter

`engine.Adapter` gains `Runtime bool`: true for an adapter that starts a vendor's program (`claude`, `antigravity`),
false for `native`. The core reads `DUQ_ENGINE`: for `Runtime` false it builds the adapter in its own process, as
today; for `Runtime` true it builds `remote.Client` (D-2) on `DUQ_ENGINE_ADDR` (compose: `engine:9091`) and reads
neither `DUQ_ENGINE_COMMAND` nor `DUQ_ENGINE_DIR`. The installer's `noRuntime` rule reads this field instead of
`Setup.Install`.

### D-2. The engine port over gRPC

`proto/duq/engine/v1/engine.proto` declares `EngineService.Step(StepRequest) returns (stream StepResponse)`:
`StepRequest` carries every field of `engine.Request` except `Watch`; each `StepResponse` is one of `watched` (a
`dialog.Message` handed to `Watch`), `reply` (every field of `engine.Reply`; the last event of a successful call) or
`failure` (the last event of a failed call: `kind`, one of `SIGNED_OUT`, `NO_TEXT`, `CUT_OFF`, `REFUSED`, `TIMEOUT`,
`NO_USAGE`, `OTHER`, and `text`, the error's text).

`internal/engine/remote` holds both sides. `remote.Client` implements `engine.Engine` on a
`grpc.ClientConnInterface`: it calls `Watch` for each `watched`, returns the `reply`, and for a `failure` returns an
error whose text is `text` and which `errors.Is` reports as the port's error of that kind (`OTHER` matches none). A
cancelled context cancels the call. `remote.Server` serves `EngineService` from any `engine.Engine` by the reverse
mapping; it serves one call at a time, as the core makes one. Connections use
`grpc.WithTransportCredentials(insecure.NewCredentials())`; a connection is made on the first call, and a service
that is down fails the call with gRPC's `Unavailable`.

Rejected: the bus. A stream of replies on NATS needs a protocol of its own (order, end, cancellation) that gRPC
already is. Rejected: gRPC status codes for the port's errors: seven kinds do not map one to one, and a transport
failure must stay distinguishable from the adapter's.

### D-3. The command `duq engine`

`duq engine` reads `DUQ_ENGINE`, `DUQ_ENGINE_COMMAND`, `DUQ_ENGINE_DIR`, `DUQ_ENGINE_TIMEOUT` and
`DUQ_ENGINE_GRPC_ADDR` (compose: `:9091`), and no other variable. It builds the adapter as the core builds it today,
with the credentials of D-4, and serves `EngineService` and gRPC's health service (`google.golang.org/grpc/health`)
until `SIGINT` or `SIGTERM`, then stops at once. It refuses an adapter whose `Runtime` is false with
`duq: DUQ_ENGINE: the engine <name> has no runtime`. `duq engine healthcheck` asks the health service at
`DUQ_ENGINE_GRPC_ADDR` and exits with 0 when it serves and 1 otherwise.

Rejected: a second program `duq-engine`. What isolates the runtime is the container's environment, mounts and
network, not the name of the executable; one program is less to build, ship and document.

### D-4. The runtime's sign-in stays with the runtime

`internal/credentials/file` implements `engine.Credentials` on the one file `<DUQ_ENGINE_DIR>/credential`: `Save`
writes a temporary file of mode 0600 in that directory and renames it over the file; `Load` of a missing file
reports that nothing is kept; `Remove` of a missing file is no error. `duq engine` and `duq login` build the
adapter's credentials by the adapter's kind: the file for `Runtime` true, the store of secrets (`secrets`, D-6) for
`Runtime` false. For `Runtime` true `duq login` reads neither `DUQ_POSTGRES_DSN` nor `DUQ_STORE_KEY`.

### D-5. The stack

In `deploy/compose.yaml` the service `engine` runs the core's image with `command: ["engine"]`, the health check
`duq engine healthcheck`, the runtime's mount and the volume `engine-data` that the service `duq` loses,
`profiles: ["runtime"]`, and the one network `runtime`. Its environment is exactly the five variables of D-3. The
service `duq` is on the networks `default` and `runtime` and gains
`depends_on: engine: {condition: service_healthy, required: false}`, so that with the profile the core starts after
the runtime's service. Postgres and NATS stay on `default` only. `.env.example` gains `COMPOSE_PROFILES=`; the
installer writes `runtime` when the chosen adapter's `Runtime` is true and an empty value otherwise.

### D-6. The installer

The installer runs the status and the sign-in as `docker compose run --rm <service> login --status` and
`docker compose run --rm <service> login`, where the service is `engine` for an adapter whose `Runtime` is true and
`duq` otherwise. The order of its steps is unchanged.

### D-7. The Antigravity runtime gets a clean environment

`internal/engine/antigravity` sets `cmd.Env` to exactly `HOME`, `AGY_CLI_FORCE_FILE_TOKEN_STORAGE` and
`AGY_CLI_AUTO_COMPACT_OVERRIDE`, without `os.Environ()`.

### D-8. Import rules

`.golangci.yaml`: `internal/engine/remote` imports the engine port, `internal/dialog`, `internal/gen` and gRPC, and
no adapter; `internal/credentials/file` is imported by `cmd/duq` only.

## Risks / Trade-offs

- [The Antigravity CLI may need a variable the clean environment lacks] → verified on production with the engine
  `antigravity` (task 5.3); a variable it needs is added by name to D-7.
- [The service `engine` shares a network with the core] → it reaches the core's HTTP port, which serves the health
  and the node lookup and changes nothing; it has no route to Postgres or NATS and holds no password of them.
- [The token of `claude` is a readable file] → it is in a volume only the runtime's container mounts, where the
  CLI that uses it runs; the owner decided that a vendor's runtime keeps its own sign-in.
- [An installation that kept the token of `claude` in the database] → the engine is signed out after this change;
  the install command signs it in again.
