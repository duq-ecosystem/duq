## Context

`internal/connectors/manager` has the actions `Search`, `Connect`, `Key`, `SetTools`, `Refresh`, `Remove` and
`List`. The engine is shown and switched by `internal/command/enginecommand`, given by `cmd/duq` the engine
the core runs on, the names of the adapters and the switch made of `nodes.SwitchEngine`.

Each self-hosted installation serves its client directly over HTTPS at `DUQ_CLIENT_ORIGIN` (an IP address or a
domain name) using `github.com/caddyserver/certmagic` with Let's Encrypt TLS-ALPN-01 on `DUQ_CLIENT_PORT`.

## Goals / Non-Goals

**Goals:** one set of actions, one declared interface, one check of who calls; a second client needs no change of
the core; direct HTTPS per installation with no domain-name requirement and no hub tunnel.

**Non-Goals:** a separate reverse-proxy container or routing Mini App traffic through `duq-hub`.

## Decisions

### D-1. The actions return values

The manager's actions return values of the package `connectors`: `Search` → `[]Offer`, `Connect`, `Key`, `Refresh` →
`Outcome`, `SetTools`, `Remove` → `Connector`, `List` → `[]ConnectorStatus`. An owner-facing refusal is an error of
the type `connectors.ActionRefusalError`.

`internal/connectors/manager/text.go` turns these values into the chat/tool texts; `Commands` and `NewProvider` call it.
The engine's actions become `enginecommand.Engines`, which `cmd/duq` builds once and passes to `enginecommand.New` and
to the client handlers.

### D-2. The interface

`proto/duq/client/v1/client.proto` declares `ClientService`:

| Method | Action |
|---|---|
| `ListConnectors` | `Manager.List` |
| `SearchConnectors(query)` | `Manager.Search` |
| `Connect(server)` | `Manager.Connect` |
| `GiveKey(connector, key)` | `Manager.Key` |
| `SetTools(connector, tools, state)` | `Manager.SetTools` |
| `RefreshConnector(connector)` | `Manager.Refresh` |
| `RemoveConnector(connector)` | `Manager.Remove` |
| `GetEngine` | `Engines.Current` |
| `SwitchEngine(name)` | `Engines.Switch` |

An `ActionRefusalError` maps to Connect error `failed_precondition`; any other error maps to `internal`. The handlers
in `internal/client` translate messages and call the actions directly without an approval card.

### D-3. Who calls

A request carries `Authorization: tma <initData>`. An interceptor in `internal/client` delegates validation to a
closure built in `cmd/duq` from the default channel adapter's `ValidateLaunch` (`initdata.Validate` with the bot's
token and `DUQ_CLIENT_LAUNCH_AGE`), then checks that the user ID belongs to the owner's account in `identity`.
Otherwise it returns `unauthenticated`.

### D-4. The rule and its tests

- `docs/architecture.md` gains `A-26`: a client reaches the core only through `ClientService`; a chat command, a
  model's tool and a handler of `ClientService` call the same action and hold no logic.
- A unit test of `internal/client` checks 1-to-1 pairing between `ClientService` RPCs and exported actions of
  `manager.Manager` and `enginecommand.Engines`.
- A table-driven unit test runs actions three ways — command, tool, RPC — over equal in-memory stores and asserts
  identical final store state.
- `.golangci.yaml` (`depguard`): `internal/client` imports no store and no adapter.

### D-5. Direct HTTPS with `certmagic`

`cmd/duq/outside.go` provides `listenClientTLS(ctx, addr, host, certDir)` using `certmagic.NewDefault()` with
`certmagic.FileStorage{Path: certDir}` and `certmagic.ACMEIssuer{CA: certmagic.LetsEncryptProductionCA, Agreed: true,
DisableHTTPChallenge: true, Profile: acmeProfile(host)}`, where `acmeProfile(host)` returns `"shortlived"` when
`net.ParseIP(host) != nil` and `""` for a domain name. `cmd/duq/core.go` serves `ClientService` and the embedded
Mini App (`internal/webapp`) over this TLS listener on `DUQ_CLIENT_ADDR` (mapped from `DUQ_CLIENT_PORT`).

### D-6. The button that opens the client

`channel.Clients` provides `SendClient(ctx, address, text, label, url)` and `SetClient(ctx, address, label, url)`.
Where a connection outside the client stops at a key, the owner is sent `<title> needs a key: <description>` with the
button `Open Duq` at `<DUQ_CLIENT_ORIGIN>/#/connectors/<name>`, and the model is told
`<title> needs a key. Duq showed the owner where to give it.`. Where a sign-in begins outside the client, the owner
is sent `<title> asks for a sign-in.` with the same button.

## Structure

| Package | What changes | Decisions |
|---|---|---|
| `proto/duq/client/v1`, `internal/gen` | `ClientService` and its generated code | D-2 |
| `internal/client` (new) | Handlers of `ClientService` and auth interceptor | D-2 … D-4 |
| `internal/connectors`, `internal/connectors/manager` | Typed action returns, `ActionRefusalError`, `text.go` | D-1, D-6 |
| `internal/command/enginecommand` | `Engines` | D-1 |
| `internal/channel`, `internal/channel/adapter`, `internal/channel/telegram` | `Clients.SendClient`, `SetClient`, `ValidateLaunch` | D-3, D-6 |
| `cmd/duq` | Direct HTTPS server via `certmagic`, `DUQ_CLIENT_*` config | D-3, D-5 |

## Risks / Trade-offs

- Let's Encrypt TLS-ALPN-01 requires `DUQ_CLIENT_PORT=443` reachable from the internet → standard ACME requirement
  for IP certificates without DNS-01 or a domain; any self-hosted server can expose port 443.
