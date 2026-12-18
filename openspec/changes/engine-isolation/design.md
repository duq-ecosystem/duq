## Context

After `gateway` the core still builds the engine adapter (`cmd/duq/core.go`), starts the runtime as a child and keeps
the engine's key in the plain table `credentials`. The engine port (`internal/engine`) is one method, `Step`, with a
callback `Watch` that reports what the model writes while it answers (`live-answer`), and a `Credentials` port of
three methods. The adapter `native` reads its key from `Credentials` and sets `Authorization: Bearer <key>` on each
call to `<DUQ_ENGINE_URL>/chat/completions`. The bus (`internal/bus`) carries a request and one reply; it has no
stream.

## Goals / Non-Goals

**Goals:** the model call stays in the core; no engine key and no vendor's program in the core's container; the
adapters unchanged in what they send; one sign-in command.

**Non-Goals:** the node (`node-link`); a sandbox of tools; a filter of the runtime's network.

## Decisions

### D-1. Which process runs an adapter

`engine.Adapter` gains `Runtime bool`: true for an adapter that starts a vendor's program (`claude`, `antigravity`),
false for `native`. The core reads `DUQ_ENGINE`: for `Runtime` false it builds the adapter in its own process (D-2);
for `Runtime` true it builds `remote.Client` (D-4) on `DUQ_ENGINE_ADDR` (compose: `engine:9091`). The installer's
`noRuntime` rule reads this field instead of `Setup.Install`.

Rejected: every adapter in `duq-engine`. The owner decided that the model call of the cognitive loop is made by the
core.

### D-2. The native engine calls the provider through the gateway

`engine.Adapter` gains `Authorize func(r *http.Request, key string)`: how the adapter's provider is given the key; for
`native` it sets `Authorization: Bearer <key>`; an adapter with a runtime leaves it nil. An adapter built with
`engine.Config.Credentials` nil calls `Config.URL` without a key.

The core builds `native` with `Credentials` nil and `DUQ_ENGINE_URL`, which compose sets for the service `duq` to
`http://gateway:8082`. The gateway reads `DUQ_ENGINE`, and for an adapter with `Authorize` also `DUQ_ENGINE_URL` (the
provider's address from `.env`) and `DUQ_GATEWAY_PROVIDER_ADDR` (compose: `:8082`). `internal/gateway/provider` is an
`http.Handler` on `net/http/httputil.ReverseProxy`: it reads the secret `engine/<DUQ_ENGINE>` from the store, sets
the outbound URL to the provider's address joined with the request's path, calls `Authorize`, and copies the answer
back as it arrives, so the stream of `live-answer` is unchanged. Without a kept secret it answers 401, which the
adapter reports as it reports a provider that refuses the key (`engine.ErrSignedOut`). The handler sets no time
limit: the adapter's `DUQ_ENGINE_TIMEOUT` bounds the call, and a cancelled call cancels the outbound one. The port is
not published.

Rejected: an `HTTPS_PROXY` with a certificate authority of Duq (interception; the owner refused it). Rejected: the
adapter inside the gateway (the model call would leave the core).

### D-3. The credentials service of the gateway

The gateway serves the gRPC service `duq.engine.v1.CredentialsService` (`Load`, `Save`, `Remove`: the three methods
of `engine.Credentials`, for the one secret `engine/<DUQ_ENGINE>`; a request names no engine) on the Unix socket
`DUQ_GATEWAY_ENGINE_SOCKET`, which compose sets to `/run/duq/gateway.sock` in the volume `engine-socket`. That volume
is mounted into the services `gateway` and `engine` only, so the core has no way to the service. The gateway removes
a socket file left by an earlier run before it listens. The service serves every adapter; for `native` only the
sign-in uses it.

Rejected: a TCP port. Every container of a Compose network reaches every port of it, the core included.

### D-4. The engine port over gRPC

`proto/duq/engine/v1/engine.proto` declares `EngineService.Step(StepRequest) returns (stream StepResponse)`:
`StepRequest` carries every field of `engine.Request` except `Watch`; each `StepResponse` is one of `watched` (a
`dialog.Message` handed to `Watch`), `reply` (every field of `engine.Reply`; the last event of a successful call) or
`failure` (the last event of a failed call: `kind`, one of `SIGNED_OUT`, `NO_TEXT`, `CUT_OFF`, `REFUSED`, `TIMEOUT`,
`NO_USAGE`, `OTHER`, and `text`, the error's text).

`internal/engine/remote` holds both sides. `remote.Client` implements `engine.Engine` on a
`grpc.ClientConnInterface`: it calls `Watch` for each `watched`, returns the `reply`, and for a `failure` returns an
error whose text is `text` and which `errors.Is` reports as the port's error of that kind (`OTHER` matches none). A
cancelled context cancels the call. `remote.Server` serves `EngineService` from any `engine.Engine` by the reverse
mapping; it serves one call at a time, as the core makes one. `remote.Credentials` and `remote.CredentialsServer` do
the same for `engine.Credentials`. Connections use `grpc.WithTransportCredentials(insecure.NewCredentials())`; a
connection is made on the first call, and a service that is down fails the call with gRPC's `Unavailable`.

Rejected: the bus. A stream of replies on NATS needs a protocol of its own (order, end, cancellation) that gRPC
already is. Rejected: gRPC status codes for the port's errors: seven kinds do not map one to one, and a transport
failure must stay distinguishable from the adapter's.

### D-5. The program `duq-engine`

`cmd/duq-engine` reads `DUQ_ENGINE` and `DUQ_GATEWAY_ENGINE_SOCKET`, and by the adapter `DUQ_ENGINE_COMMAND`,
`DUQ_ENGINE_DIR`, `DUQ_ENGINE_TIMEOUT` (an adapter with a runtime) or `DUQ_ENGINE_URL` (the provider's address, an
adapter without one). It builds the adapter's configuration with `engine.Config.Credentials` on
`remote.Credentials`.

Without an argument it serves `EngineService` and gRPC's health service (`google.golang.org/grpc/health`) on
`DUQ_ENGINE_GRPC_ADDR` (compose: `:9091`) until `SIGINT` or `SIGTERM`, then stops at once. It refuses an adapter
whose `Runtime` is false with `duq-engine: DUQ_ENGINE: the engine <name> has no runtime`. `duq-engine healthcheck`
asks the health service at `DUQ_ENGINE_GRPC_ADDR`.

`duq-engine login` and `duq-engine login --status` are `cmd/duq/login.go` moved, for every adapter: the adapter's
sign-in and status unchanged, with the secret kept through `remote.Credentials`. A failure of the credentials service is
reported with the name `DUQ_GATEWAY_ENGINE_SOCKET`.

### D-6. The stack

In `deploy/compose.yaml` the service `engine` runs the core's image with `entrypoint: ["duq-engine"]`, has the
runtime's mount and the volume `engine-data` that the service `duq` loses, `profiles: ["runtime"]`, `depends_on`
`gateway` healthy, the volume `engine-socket`, and the one network `runtime`. The service `gateway` gains the volume
`engine-socket`. The service `duq` is on `default` and `runtime` and gains
`depends_on: engine: {condition: service_healthy, required: false}`, so that with the profile the core starts after
the runtime's service. `.env.example` gains `COMPOSE_PROFILES=`; the installer writes `runtime` when the chosen
adapter's `Runtime` is true and an empty value otherwise.

### D-7. The installer

The installer runs the status and the sign-in as `docker compose run --rm engine login --status` and
`docker compose run --rm engine login`, for every engine; Compose starts the gateway first by `depends_on`. So that
the started gateway is not a second reader of the channel while the owner is paired, the installer's steps are in
this order: the channel's credential, the pairing of the owner (`gateway pair`), the engine's sign-in, the start of
the stack.

### D-8. The table `credentials` is dropped

`0008_drop_credentials.sql` drops the table. `internal/credentials/postgres` is removed; the gateway's
`engine.Credentials` is the store of secrets under the name `engine/<DUQ_ENGINE>`.

### D-9. The Antigravity runtime gets a clean environment

`internal/engine/antigravity` sets `cmd.Env` to exactly `HOME`, `AGY_CLI_FORCE_FILE_TOKEN_STORAGE` and
`AGY_CLI_AUTO_COMPACT_OVERRIDE`, without `os.Environ()`.

### D-10. Import rules

`.golangci.yaml`: `internal/engine/registry` is imported by `cmd/duq`, `cmd/duq-gateway`, `cmd/duq-engine` and
`internal/install` only; `internal/gateway/provider` is imported by `cmd/duq-gateway` only and imports no adapter.

## Risks / Trade-offs

- [The Antigravity CLI may need a variable the clean environment lacks] → verified on production with the engine
  `antigravity` (task 7.3); a variable it needs is added by name to D-9.
- [The service `engine` shares a network with the core] → it reaches the core's HTTP port, which serves the health
  and the node lookup and changes nothing; it has no route to Postgres or NATS.
- [The core can spend the provider's key through the gateway] → it cannot read or send it elsewhere; a limit of
  spending is not part of this change.
- [The token of `claude` is in the memory of `duq-engine`] → that program must hand it to the vendor's CLI; it is in
  no file, and the core has no route to the service that returns it.
