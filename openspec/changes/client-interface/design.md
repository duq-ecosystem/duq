## Context

`connectors.Manager` has the actions `Search`, `Connect`, `Key`, `SetTools`, `Refresh`, `Remove` and `List`; each
returns a text, used as it is by the chat commands (`Manager.Command`) and by the model's tools (`Provider`). The
engine is shown and switched inside `internal/agent/engine.go`. The core's public listener (`cmd/duq/public.go`)
serves `GET /oauth/client.json` and `GET /oauth/callback`. The installer asks the address, which may be empty, and
whether Duq serves it; `compose.yaml` has the service `edge`, Caddy, in a profile.

Read for this design: Telegram's documents of Mini Apps and of the Bot API (`WebAppInfo.url` is "an HTTPS URL";
the validation of `initData`); OpenClaw's Mini App (launch data checked by HMAC with a bounded age, then the owner
checked) and its one typed protocol for every client, checked in its pipeline; Hermes, whose dashboard and terminal
client share no protocol; ConnectRPC.

## Goals / Non-Goals

**Goals:** one set of actions, one declared interface, one check of who calls; a second client needs no change of
the core.

**Non-Goals:** see the proposal.

## Decisions

### D-1. The actions return values

`Manager`'s actions return values of the package `connectors`: `Search` → `[]Offer{Name, Title, Description,
Package, NeedsKey, Checked}`, `Checked` true only for a server of the list shipped with Duq; `Connect`, `Key`, `Refresh` → `Outcome{Connector, State, Asks}` where `State` is `connected`,
`waits for a key`, `waits for a sign-in` and `Asks` holds the description of the key or the link of the sign-in;
`SetTools`, `Remove` → the changed `Connector`; `List` → `[]Connector` with their tools. A refusal the owner is told
(`No connector <name>.` and the like) is an error of the type `connectors.Refusal`.

`internal/connectors/text.go` is the one place that turns these values into the texts of today, unchanged;
`Manager.Command` and `Provider` call it. The engine's two actions move from the agent's command into
`agent.Engines`: `Current() (name string, others []string)` and `Switch(ctx, name) error`, used by `/engine` and by
the handlers.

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

A `Refusal` is the Connect error `failed_precondition` with its text; any other error is `internal`. The Go code
is generated into `internal/gen` by `buf generate` with `protoc-gen-connect-go`. The handlers, `internal/client`,
translate messages and call the actions; they are mounted on the public listener under ConnectRPC's path
`/duq.client.v1.ClientService/`. The owner's press in a client is the owner's own act, so the handlers call the
actions directly, without an approval card.

### D-3. Who calls

A request carries `Authorization: tma <initData>`. An interceptor of `internal/client` checks it with
`initdata.Validate(initData, <the channel's credential>, DUQ_CLIENT_LAUNCH_AGE)` and then that its `user.id` is the
owner's account of the channel `telegram` in `identity`; otherwise the answer is `unauthenticated`. The check is
given to `internal/client` as `func(header string) error` by `cmd/duq`, built from what the channel adapter
declares, so `internal/client` names no channel. `DUQ_CLIENT_LAUNCH_AGE` is in seconds, default 86400.

### D-4. The rule and its tests

- `docs/architecture.md` gains `A-25`: a client reaches the core only through `ClientService`; a chat command, a
  model's tool and a handler of `ClientService` call the same action and hold no logic.
- A unit test of `internal/client` reads the methods of `ClientService` by protobuf reflection and the exported
  actions of `connectors.Manager` and `agent.Engines` by `reflect`, and fails when an action has no method or a
  method no action, by the table of D-2 kept in the test.
- One table-driven unit test runs every action three ways — by its command, by its tool, by its method — over the
  in-memory stores, and requires the same state of the stores after each.
- `.golangci.yaml` (`depguard`): `internal/client` imports no store and no adapter; `buf breaking` already guards
  the declared interface.

### D-5. The address, one way

`publicURL` of the installer asks `Address of Duq` until it is `https://<host>` without a path. The host is a
name or an IP address: an installation needs no domain. `Options.Outbound`, given by `cmd/duq`, returns the
machine's address to the internet — the local address of a UDP socket connected to a public address, which sends
nothing; when it is a public address (not private, shared, loopback or link-local), `https://<it>` is the
question's default, taken by Enter and by a run with no input. Without such a default an empty answer is asked
again, and a run with no input and no kept address fails with
`Duq needs its address: run the install command and give it.`.

The service `edge` is configured by a Caddyfile given inline in `compose.yaml` (`configs` with `content`): the site
`{$DUQ_PUBLIC_HOST}` with `reverse_proxy duq:8081` and
`tls { issuer acme https://acme-v02.api.letsencrypt.org/directory { profile shortlived } }`. Let's Encrypt gives a
certificate of an IP address only under the profile `shortlived` (valid 160 hours, renewed by Caddy), and Caddy asks
for one only with this explicit issuer; the same configuration serves a name, so there is one path. Verified on
20.12.2026 on the production server: Caddy 2.11.9 of the project's mirror obtained the certificate of the server's
IP address by http-01, Telegram for Android opened a Mini App at `https://<IP>/` with its launch data, and the
authorization servers of Linear, Notion and Sentry registered a client with a redirect address on an IP address. `DUQ_PUBLIC_EDGE`, its question, the printed line
and `DUQ_PUBLIC_PORT` are deleted; the service `edge` has no profile and reaches the core as `duq:8081`.

When `docker compose ps` shows no running `edge`, the installer opens a listener on `:80` and `:443` and closes it;
a port that cannot be listened on stops it with
`Duq serves <address> itself and needs the ports 80 and 443 free; port <n> is taken.` (`Options.Free`, the real one
given by `cmd/duq`). The service `edge` gains the health check
`wget -q -O /dev/null https://${DUQ_PUBLIC_HOST}/oauth/client.json`, so `docker compose up --wait` fails when the
address does not answer.

### D-6. The button that opens the client

`channel` gains `Clients`: `SendClient(ctx, address, text, label, path string) error` sends a message with one
button that opens the client at `<public address><path>`; the Telegram adapter sends an inline button `web_app`.
Where a connection stops at a key or a sign-in begins outside the client, the owner is sent
`<title> needs a key: <description>` or `<title> asks for a sign-in.` with the button `Open Duq` at
`/#/connectors/<name>`. The model is told `<title> needs a key. Duq showed the owner where to give it.`, or the
same of a sign-in.

## Risks / Trade-offs

- An installation needs a public IP address and the ports 80 and 443 → the price of a client in Telegram; stated
  in `README.md` before the install command. A domain is optional.
- Caddy marks the option `profile` experimental → the pinned image is the one verified; a new Caddy is verified by
  the scenario "Duq obtains the certificate of its address" before its digest is taken.
- An authorization server may refuse a redirect address on an IP address → the owner gives a domain as the address.
- The launch data is good for `DUQ_CLIENT_LAUNCH_AGE` → a copy of it acts as the owner for that time; it travels
  only over HTTPS to Duq's own address.

## Migration Plan

On production: free the ports 80 and 443, remove `DUQ_PUBLIC_EDGE` and `DUQ_PUBLIC_PORT` from `.env`, deploy.
