## Why

The owner uses Duq by words and voice in the chat and, at most, presses buttons in a client. Today everything that
is not a conversation — the connected MCP servers, their tools, a server's key, a sign-in, the engine — is reachable
only by debugging commands of the chat. The project owner requires a client for the user from this version on, and
one interface of the core through which every client works, so that a client added later cannot differ in logic;
the rule is to be held by tests. The first client is a Telegram Mini App (the change `mini-app`).

Two things follow from Telegram's rules for a Mini App and are part of this change:

- A Mini App is a page at an HTTPS address the owner's phone opens. Each self-hosted installation serves its own
  HTTPS listener directly via `certmagic` (Let's Encrypt TLS-ALPN-01 on `DUQ_CLIENT_PORT`, using the `shortlived`
  ACME profile when `DUQ_CLIENT_ORIGIN` is an IP address, so no domain name, external proxy, or central hub tunnel
  is required).
- A value typed into a client reaches the core without passing the chat, so a server's key is given in the client.

## What Changes

- New: the client interface `ClientService`, declared in `proto/duq/client/v1` and served by ConnectRPC on the
  core's HTTPS listener: the connected servers and their tools, the catalogue, connecting, a server's key, a
  sign-in, a tool's state, refreshing, removing, the engines and the switch.
- New: direct HTTPS listener in `cmd/duq/outside.go` using `github.com/caddyserver/certmagic` with TLS-ALPN-01
  (and `shortlived` profile for IP literals) storing certificates in `DUQ_CLIENT_CERT_DIR`.
- The actions over the connectors and the engine return values. The chat commands, the model's tools and the
  handlers of `ClientService` are adapters over the same actions and hold no logic of their own; a test fails when
  an action has no method of `ClientService`, and an import rule forbids an adapter to reach a store.
- A request of a client is the owner's when it carries Telegram's signed launch data of the owner's account, not
  older than `DUQ_CLIENT_LAUNCH_AGE`. The installation checks it with the bot's token, which never leaves the
  installation.
- A server that needs a key is told to the owner with a button that opens the client at that server, and the model
  is told only that the owner was shown where to give it. A sign-in begun outside the client is also sent to the
  owner with that button, beside the link `connector-sign-in` gives.

## What is stored

- TLS certificates and ACME state managed by `certmagic` in `DUQ_CLIENT_CERT_DIR` (`certs-data` volume in
  `deploy/compose.yaml`).
- `.env` gains `DUQ_CLIENT_ORIGIN`, `DUQ_CLIENT_PORT`, and `DUQ_CLIENT_LAUNCH_AGE`. No database table.

## What is deliberately absent

- Any dependency on `duq-hub` or `*.heyduq.com` for the client or Mini App: every installation serves its own HTTPS.
- A separate reverse proxy container (such as Caddy or nginx).
- A domain-name requirement: Let's Encrypt issues short-lived IP certificates over TLS-ALPN-01.
- A session, a token or a password of a client: every request is checked by its launch data.
- The conversation itself in the client: the chat is the place of the conversation.
- Any other client than the Mini App.

## Capabilities

### New Capabilities

- `client-interface`: the one interface of the core for clients, the direct HTTPS listener it is served on, and who may call it.

### Modified Capabilities

- `external-connectors`: a server that needs a key is told with a button of the client, and the key is given there.

## Impact

- `proto/duq/client/v1`, `internal/gen`, new package `internal/client` (the handlers and the check of a request),
  `internal/connectors/manager` (the actions return values; `text.go`, the one place that words them),
  `internal/command/enginecommand` (the engine's actions as `Engines`), `internal/channel/adapter` and
  `internal/channel/telegram` (a button that opens the client and `ValidateLaunch`), `cmd/duq` (`core.go`,
  `outside.go`), `deploy/.env.example`, `deploy/compose.yaml`, `Dockerfile`, `.golangci.yaml`, `test/integration`.
- `docs/architecture.md` (`A-26`), `AGENTS.md`.
- New Go modules: `connectrpc.com/connect` (Apache-2.0, CNCF), `github.com/telegram-mini-apps/init-data-golang`
  (MIT), `github.com/caddyserver/certmagic` (Apache-2.0).
