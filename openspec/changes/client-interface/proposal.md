## Why

The owner uses Duq by words and voice in the chat and, at most, presses buttons in a client. Today everything that
is not a conversation — the connected MCP servers, their tools, a server's key, a sign-in, the engine — is reachable
only by debugging commands of the chat. The project owner requires a client for the user from this version on, and
one interface of the core through which every client works, so that a client added later cannot differ in logic;
the rule is to be held by tests. The first client is a Telegram Mini App (the change `mini-app`).

Two things follow from Telegram's rules for a Mini App and are part of this change:

- A Mini App is a page at an HTTPS address. Every installation therefore has a public address, and Duq serves it
  itself: the question whether another web server serves it, added by `connector-sign-in`, is removed.
- A value typed into a client reaches the core without passing the chat, so a server's key is given in the client.

## What Changes

- New: the client interface `ClientService`, declared in `proto/duq/client/v1` and served by ConnectRPC on the
  core's public listener: the connected servers and their tools, the catalogue, connecting, a server's key, a
  sign-in, a tool's state, refreshing, removing, the engines and the switch.
- The actions over the connectors and the engine return values. The chat commands, the model's tools and the
  handlers of `ClientService` are adapters over the same actions and hold no logic of their own; a test fails when
  an action has no method of `ClientService`, and an import rule forbids an adapter to reach a store.
- A request of a client is the owner's when it carries Telegram's signed launch data of the owner's account, not
  older than `DUQ_CLIENT_LAUNCH_AGE`.
- **BREAKING** The public address is asked from every owner and cannot be left empty; Duq always serves it itself
  (the service `edge`). `DUQ_PUBLIC_EDGE`, its question, the line `Forward … to …` and the port `DUQ_PUBLIC_PORT` on
  `127.0.0.1` are removed. The installer says which of the ports 80 and 443 is taken, and the stack is healthy only
  when the address answers.
- A server that needs a key, or a sign-in, is told to the owner with a button that opens the client at that server.
  A sign-in started in the client returns to the client's address, as before.

## What is stored

Nothing new. `.env` loses `DUQ_PUBLIC_EDGE` and `DUQ_PUBLIC_PORT` and gains `DUQ_CLIENT_LAUNCH_AGE`.

## What is deliberately absent

- A session, a token or a password of a client: every request is checked by its launch data.
- Any way to serve the address by another web server, a tunnel or another port.
- An address without a domain (a certificate for the server's IP address): Telegram's documents do not say a Mini
  App may have such an address, and it was not verified.
- The conversation itself in the client: the chat is the place of the conversation.
- Any other client than the Mini App.

## Capabilities

### New Capabilities

- `client-interface`: the one interface of the core for clients, and who may call it.

### Modified Capabilities

- `install`: the public address is asked of everybody and served by Duq only.
- `connector-sign-in`: no installation is without a public address.
- `external-connectors`: a server that needs a key is told with a button of the client.

## Impact

- `proto/duq/client/v1`, `internal/gen`, new package `internal/client` (the handlers and the check of a request),
  `internal/connectors` (`Manager` returns values; `text.go`, the one place that words them), `internal/agent`
  (`engine.go`, `connect.go`), `internal/channel` and `internal/channel/telegram` (a button that opens the client),
  `cmd/duq` (`public.go`), `internal/install`, `deploy/compose.yaml`, `deploy/.env.example`, `.golangci.yaml`,
  `test/compose`, `test/integration`.
- `docs/architecture.md` (the client interface as a rule `A-25`), `docs/capabilities.md`, `AGENTS.md`, `README.md`.
- New Go modules: `connectrpc.com/connect` (Apache-2.0, CNCF) and
  `github.com/telegram-mini-apps/init-data-golang` (MIT).
- The production installation: its ports 80 and 443 are held by a web server of another project of the owner; they
  have to be free before this change is deployed.
