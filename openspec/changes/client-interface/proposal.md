## Why

The owner uses Duq by words and voice in the chat and, at most, presses buttons in a client. Today everything that
is not a conversation — the connected MCP servers, their tools, a server's key, a sign-in, the engine — is reachable
only by debugging commands of the chat. The project owner requires a client for the user from this version on, and
one interface of the core through which every client works, so that a client added later cannot differ in logic;
the rule is to be held by tests. The first client is a Telegram Mini App (the change `mini-app`).

Two things follow from Telegram's rules for a Mini App and are part of this change:

- A Mini App is a page at an HTTPS address the owner's phone opens. The owner decided on 22.12.2026 that an
  installation has no public address, no inbound port and no certificate: everything that must be reached from the
  outside goes through the project's hub at `DUQ_HUB_URL` (`sign-in-return`), and the installation only makes
  outgoing requests to it. The client's HTTPS origin is therefore the hub's, and what the client shows and sends
  travels over a link the installation opens to the hub and holds.
- A value typed into a client reaches the core without passing the chat, so a server's key is given in the client.

## What Changes

- New: the client interface `ClientService`, declared in `proto/duq/client/v1` and served by ConnectRPC on the
  handler of the hub link: the connected servers and their tools, the catalogue, connecting, a server's key, a
  sign-in, a tool's state, refreshing, removing, the engines and the switch.
- New: the hub link. At its start the core dials `<DUQ_HUB_URL>/link` as a WebSocket, through the core's transport
  of `cmd/duq/outside.go`, and serves HTTP/2 over it; the hub sends every request of the installation's client
  origin `https://<link id>.<hub host>` over it, untouched. The link is opened again after each end, with the
  pause of the node's tunnel. The installation opens no port.
- The link id is derived, not registered: the core keeps one random key in the secret `hub/link` and presents it
  when it dials; the id is the first 26 characters of the lower-case base32 of the key's SHA-256. Only the holder of
  the key can hold the link of its id, and the hub keeps no table of installations.
- The actions over the connectors and the engine return values. The chat commands, the model's tools and the
  handlers of `ClientService` are adapters over the same actions and hold no logic of their own; a test fails when
  an action has no method of `ClientService`, and an import rule forbids an adapter to reach a store.
- A request of a client is the owner's when it carries Telegram's signed launch data of the owner's account, not
  older than `DUQ_CLIENT_LAUNCH_AGE`. The installation checks it with the bot's token, which never leaves the
  installation; the hub forwards the launch data untouched.
- A server that needs a key is told to the owner with a button that opens the client at that server, and the model
  is told only that the owner was shown where to give it. A sign-in begun outside the client is also sent to the
  owner with that button, beside the link `connector-sign-in` gives.

## What the hub serves for this change

The hub is the separate private repository `duq-ecosystem/duq-hub`. This repository specifies only what the core
expects of it (`client-interface`, `What the core expects of the hub for the client`); the hub's repository
implements:

1. `GET <DUQ_HUB_URL>/link` with `Authorization: Bearer <key>`, upgraded to a WebSocket (RFC 6455); the hub
   derives the link id from the key as this change states, keeps the link in memory while it is open, and refuses
   with 409 a second link of an id that is held and with 401 a request without a key of 32 bytes.
2. Over a held link, the hub is the HTTP/2 client (RFC 9113) of the installation: the WebSocket's binary messages
   carry the bytes of one HTTP/2 connection whose server is the installation.
3. Every request to `https://<link id>.<hub host>/…` is forwarded over the link of that id, method, path, query,
   headers (`Authorization` among them) and body untouched, and its response returned untouched; a request of an
   id with no held link is answered 502. Nothing of a request or a response is kept.
4. A wildcard name and certificate for `*.<hub host>`, so every installation's client is an origin of its own.

## What is stored

- The secret `hub/link`: 32 random bytes, created by the core at its first start, because the link id must stay the
  same across restarts (the menu button and the buttons in old messages open it). It never leaves the installation
  but to the hub over TLS.
- `.env` gains `DUQ_CLIENT_LAUNCH_AGE`. No table.

## What is deliberately absent

- A public address, an inbound port, a certificate or a web server of the installation: the hub is the one origin.
- A table of installations at the hub, an account or a registration: the link id is derived from the key.
- The bot's token or a check of the launch data at the hub.
- A session, a token or a password of a client: every request is checked by its launch data.
- The conversation itself in the client: the chat is the place of the conversation.
- Any other client than the Mini App.

## Capabilities

### New Capabilities

- `client-interface`: the one interface of the core for clients, the link it is served over, and who may call it.

### Modified Capabilities

- `external-connectors`: a server that needs a key is told with a button of the client, and the key is given there.
- `secrets`: the name `hub/<name>` of the store of secrets.

## Order

`sign-in-return` (which introduces `DUQ_HUB_URL`, the hub as an outside system and deletes every public address of
an installation), `connector-outcome` and `connector-faults` are implemented and archived before this change.

## Impact

- `proto/duq/client/v1`, `internal/gen`, new package `internal/client` (the handlers and the check of a request),
  new package `internal/client/link` (the WebSocket dialed to the hub and the HTTP/2 server over it),
  `internal/connectors/manager` (the actions return values; `text.go`, the one place that words them),
  `internal/command/enginecommand` (the engine's actions as one value), `internal/channel/adapter` and
  `internal/channel/telegram` (a button that opens the client), `internal/secrets` (`Hub`), `cmd/duq` (`core.go`,
  `outside.go`), `deploy/.env.example`, `.golangci.yaml`, `test/integration`.
- `docs/architecture.md` (the client interface as a rule `A-25`, the hub link), `docs/capabilities.md`,
  `AGENTS.md`, `README.md`.
- New Go modules: `connectrpc.com/connect` (Apache-2.0, CNCF), `github.com/telegram-mini-apps/init-data-golang`
  (MIT) and `github.com/coder/websocket` (ISC); `golang.org/x/net` (BSD-3-Clause, already indirect) becomes direct
  for `http2`.
