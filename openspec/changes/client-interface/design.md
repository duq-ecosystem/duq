## Context

`internal/connectors/manager` has the actions `Search`, `Connect`, `Key`, `SetTools`, `Refresh`, `Remove` and
`List`; each returns a text, used as it is by the chat commands (`Commands`) and by the model's tools
(`NewProvider`). The engine is shown and switched by `internal/command/enginecommand`, given by `cmd/duq` the engine
the core runs on, the names of the adapters and the switch made of `nodes.SwitchEngine`.

The owner decided on 22.12.2026 that an installation has no public address, no inbound port, no certificate and no
Caddy; everything that must be reached from the outside goes through the project's hub, a separate service
(`duq-ecosystem/duq-hub`) at `DUQ_HUB_URL`, to which the installation makes outgoing requests only. `sign-in-return`
does it for the return of an OAuth sign-in with one held request per sign-in. This change is written on master after
`sign-in-return`: the core has no public listener, and `DUQ_HUB_URL` is read as `environment.Origin`.

Read for this design: Telegram's documents of Mini Apps and of the Bot API (`WebAppInfo.url` is "an HTTPS URL";
the validation of `initData`); OpenClaw's Mini App (launch data checked by HMAC with a bounded age, then the owner
checked) and its one typed protocol for every client, checked in its pipeline; Hermes, whose dashboard and terminal
client share no protocol; ConnectRPC; RFC 6455 (WebSocket) and RFC 9113 (HTTP/2); the node's tunnel of this
repository (`internal/node`, `internal/nodes/link`, `github.com/jhump/grpctunnel`).

## Goals / Non-Goals

**Goals:** one set of actions, one declared interface, one check of who calls; a second client needs no change of
the core; the client reached with no port of the installation open.

**Non-Goals:** the hub's server, configuration and deployment (its repository's; the proposal lists what it
serves); see the proposal.

## Decisions

### D-1. The actions return values

The manager's actions return values of the package `connectors`: `Search` → `[]Offer{Name, Title, Description,
Package, NeedsKey, Checked}`, `Checked` true only for a server of the list shipped with Duq; `Connect`, `Key`,
`Refresh` → `Outcome{Connector, State, Asks}` where `State` is `connected`, `waits for a key`, `waits for a
sign-in` and `Asks` holds the description of the key or the link of the sign-in; `SetTools`, `Remove` → the changed
`Connector`; `List` → `[]Connector` with their tools. A refusal the owner is told (`No MCP server is connected as
<name>.` and the like) is an error of the type `connectors.Refusal`.

`internal/connectors/manager/text.go` is the one place that turns these values into the texts of today, unchanged;
`Commands` and the provider call it. The engine's actions become one value, `enginecommand.Engines{Current, Names,
Switch}`, which `cmd/duq` makes once and gives to `enginecommand.New` and to the handlers.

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
| `GetEngine` | `Engines.Current`, `Engines.Names` |
| `SwitchEngine(name)` | `Engines.Switch` |

A `Refusal` is the Connect error `failed_precondition` with its text; any other error is `internal`. The Go code
is generated into `internal/gen` by `buf generate` with `protoc-gen-connect-go`. The handlers, `internal/client`,
translate messages and call the actions; they are mounted on the handler of the hub link (D-5) under ConnectRPC's
path `/duq.client.v1.ClientService/`. The owner's press in a client is the owner's own act, so the handlers call the
actions directly, without an approval card.

### D-3. Who calls

A request carries `Authorization: tma <initData>`. An interceptor of `internal/client` checks it with
`initdata.Validate(initData, <the channel's credential>, DUQ_CLIENT_LAUNCH_AGE)` and then that its `user.id` is the
owner's account of the channel `telegram` in `identity`; otherwise the answer is `unauthenticated`. The check is
given to `internal/client` as `func(header string) error` by `cmd/duq`, built from what the channel adapter
declares, so `internal/client` names no channel. `DUQ_CLIENT_LAUNCH_AGE` is in seconds, `86400` in
`deploy/.env.example`, no default in code.

The check is the installation's because only the installation holds the bot's token, which never leaves it. The
hub forwards the header untouched and checks nothing of it. Telegram's third-party validation (the `signature`
field, checked with Telegram's public key and the bot's id) would let the hub check the data without the token; it
is not used, since the installation has to check it anyway and a second check is a second place of one rule.

### D-4. The rule and its tests

- `docs/architecture.md` gains `A-25`: a client reaches the core only through `ClientService`; a chat command, a
  model's tool and a handler of `ClientService` call the same action and hold no logic.
- A unit test of `internal/client` reads the methods of `ClientService` by protobuf reflection and the exported
  actions of the manager and of `enginecommand.Engines` by `reflect`, and fails when an action has no method or a
  method no action, by the table of D-2 kept in the test.
- One table-driven unit test runs every action three ways — by its command, by its tool, by its method — over the
  in-memory stores, and requires the same state of the stores after each.
- `.golangci.yaml` (`depguard`): `internal/client` imports no store and no adapter; `buf breaking` already guards
  the declared interface.

### D-5. The hub link: HTTP/2 served over a WebSocket the installation dials

`internal/client/link` dials `<DUQ_HUB_URL>/link` by `websocket.Dial` of `github.com/coder/websocket`, given an
`http.Client` of the core's transport of the outside (`cmd/duq/outside.go`, whose dialer refuses an address that is
not public) and the header `Authorization: Bearer <base64url of the key of hub/link>`. It wraps the connection by
`websocket.NetConn(ctx, c, websocket.MessageBinary)` into a `net.Conn` and serves on it, by
`(&http2.Server{}).ServeConn(conn, &http2.ServeConnOpts{Handler: h})` of `golang.org/x/net/http2`, one handler `h`:
the handlers of `ClientService` and the page of `mini-app`. The hub is the HTTP/2 client of that connection
(`http2.Transport.NewClientConn`) and forwards to it every request of the installation's client origin.

When the connection ends, the link is dialed again after the pause the node's tunnel takes
(`github.com/cenkalti/backoff/v5` with gRPC's `backoff.DefaultConfig`, counted again after a link the hub
accepted), so both outgoing links of the repository wait alike. A dial answered 401 stops the core and names the
status; any other failure is dialed again.

Alternatives, rejected:

- One held outgoing request per event, as `sign-in-return` waits for a sign-in: it carries one answer from the hub
  to the installation, while the client is two-way, many requests at once, each with its answer; the hub would have
  to queue requests and match answers, which is a protocol of Duq's own.
- The reverse gRPC tunnel of the node (`grpctunnel`, the installation serving `ClientService` over a tunnel it
  opens): it carries gRPC only. A browser speaks neither gRPC nor the tunnel, so the hub would have to translate
  the Connect protocol of the page into gRPC, know `ClientService` and serve the page itself, and every installation
  would have to be of the hub's version of the interface. HTTP/2 over the link lets the hub forward bytes it does
  not read, and each installation serves its own page and interface of its own version.
- HTTP/2's extended CONNECT (RFC 8441) in place of the WebSocket: the hub runs behind the site's web server; nginx
  proxies a WebSocket upgrade to an upstream, and speaks HTTP/2 to an upstream only for gRPC.
- Server-sent events for the hub's requests and POSTs for the answers: two channels whose requests the hub would
  have to match, state at the hub.

### D-6. The link id and the client origin, derived

The core reads the secret `hub/link` at its start and, when the store holds none, puts 32 bytes of
`crypto/rand.Read` there first. The link id is the first 26 characters of
`strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(sha256(key)))`: 130 bits, a DNS
label. The client origin is `https://<link id>.<host of DUQ_HUB_URL>`.

The hub routes by the same derivation from the key the dial presents, so it needs no table of installations: a
link of an id is held only by the holder of its key, and the id in a URL (the menu button, a button of a message)
tells nothing of the key. The key is kept because the id must not change with a restart, or the buttons of old
messages would open nothing. A subdomain per installation, not a path, because the page of every installation is
code its operator chose: on one origin a page of another installation could install a service worker over the
origin and read the owner's launch data.

### D-7. The button that opens the client

`channel` gains `Clients`: `SendClient(ctx, origin, text, label, path string) error` sends a message with one
button that opens the client at `<client origin><path>`; the Telegram adapter sends an inline button `web_app`.
Where a connection stops at a key outside the client, the owner is sent `<title> needs a key: <description>` with
the button `Open Duq` at `/#/connectors/<name>`, and the model is told
`<title> needs a key. Duq showed the owner where to give it.`. Where a sign-in begins outside the client, the owner
is sent `<title> asks for a sign-in.` with the same button, and the result of the connection is the one
`connector-sign-in` states. A sign-in returns through the hub's callback (`sign-in-return`) wherever it began; the
client reads the server again when the owner returns to it (`mini-app`).

## Structure

| Package | What changes | Decisions |
|---|---|---|
| `proto/duq/client/v1`, `internal/gen` | `ClientService` and its generated code | D-2 |
| `internal/client` (new) | The handlers of `ClientService`, the interceptor of the launch data; imports `internal/connectors`, `internal/command/enginecommand`, the generated code and `connectrpc.com/connect` | D-2 … D-4 |
| `internal/client/link` (new) | The dial of the hub, the HTTP/2 server over it, the derivation of the id and the origin; imported only by `cmd/duq` | D-5, D-6 |
| `internal/connectors` | `Offer`, `Outcome`, `Refusal` | D-1 |
| `internal/connectors/manager` | The actions return values; `text.go` words them | D-1 |
| `internal/command/enginecommand` | `Engines` | D-1 |
| `internal/channel/adapter`, `internal/channel/telegram` | `Clients.SendClient`, the `web_app` button | D-7 |
| `internal/secrets` | `Hub` | D-6 |
| `cmd/duq` | The link, the handlers, the check of a request, `DUQ_CLIENT_LAUNCH_AGE` | D-3, D-5 |

Ports: `channel.Clients` is new; no other port gains a method. Stored: the secret `hub/link`. Configuration:
`DUQ_CLIENT_LAUNCH_AGE`. Libraries: `connectrpc.com/connect`, `github.com/telegram-mini-apps/init-data-golang`,
`github.com/coder/websocket` v1.8 (`dial.go`, `Dial` with `DialOptions{HTTPClient, HTTPHeader}`; `netconn.go`,
`NetConn`), `golang.org/x/net/http2` v0.64.0 (`server_common.go`, `Server.ServeConn` and `ServeConnOpts`;
`transport_common.go`, `Transport.NewClientConn`, which the tests use as the hub), read in the module cache.

Tests: the link is tested with `net.Pipe` in place of the WebSocket's connection and `http2.Transport.NewClientConn`
as the hub, and the dial with an `http.RoundTripper` of the test; the pause by the fake clock of `testing/synctest`.

## Risks / Trade-offs

- The client is reachable only while the hub runs and the link is held → the hub is the project's site, as for a
  sign-in; the chat and its debugging commands do not depend on it.
- The hub sees every request and answer of the client, a key given in the client among them → it is the project's
  own service over TLS, keeps nothing (proposal), and the owner's decision puts all outside traffic through it.
- The launch data is good for `DUQ_CLIENT_LAUNCH_AGE` → a copy of it acts as the owner for that time; it travels
  only over HTTPS to the hub and over the link.
- The hub needs a wildcard name and certificate → the hub's repository's (proposal, item 4).

## Migration Plan

Deploy after `sign-in-return`. The core makes `hub/link` at its first start and opens the link; `.env` gains
`DUQ_CLIENT_LAUNCH_AGE` from `deploy/.env.example` at the next run of the installer.
