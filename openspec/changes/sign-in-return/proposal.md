## Why

The owner decided on 22.12.2026 that the return of an OAuth sign-in to an MCP server goes through the project's own
site, one path for every installation: after the owner signs in at the service, the browser returns to the project's
site, and each installation itself fetches the outcome of its own sign-in from the site by an outgoing request. An
installation then needs no domain, no public IP address, no open port, no certificate and no Caddy, and the install
command asks what it asked in the first versions: the channel, the engine when it is not given, the channel's
credential, the engine's sign-in, the pairing. Later the owner added: "let everything go through our site; in the
future it becomes the hub of Duq's agents", and then that the hub is a separate service: it does not live in this
repository or in the image a user downloads. This change is the installation's side only: the core becomes a client
of the hub, and everything of an installation's own public address is deleted.

Today every installation is its own redirect address: the installer asks `Public address of Duq` and
`Does Duq serve this address itself?`, prints `Forward … to …`, runs the service `edge` (Caddy) on the ports 80 and
443, and the core serves `GET /oauth/client.json` and `GET /oauth/callback` on a public listener. An installation
without an address cannot sign in at all.

## What Changes

- **The hub is an outside system.** The project's site, `https://duq.example` in every example, serves Duq's Client
  ID Metadata Document `GET /oauth/client.json`, the redirect address `GET /oauth/callback`, and
  `POST /oauth/outcome`, where an installation waits for the outcome of its own sign-in. It is built and run in a
  repository of its own, which the lead sets up; this repository calls it as it calls Telegram, and specifies only
  what the core expects of it (`connector-sign-in`, `What the core expects of the hub`).
- The core takes the outcome of a sign-in from the hub: before it gives the owner the link, it opens one request
  `POST /oauth/outcome` with the link's `state`; the hub answers its headers at once and its body when the browser
  returns. The sign-ins under way stay in the core's memory as today; the code is exchanged by the core with its PKCE
  verifier, which never leaves the installation.
- One variable names the hub for the core: `DUQ_HUB_URL`, in `deploy/.env.example` with the address of the
  product's site, the one place that address is written; every example elsewhere is `https://duq.example`.
- **BREAKING** The installer's questions `Public address of Duq` and `Does Duq serve this address itself?`, its line
  `Forward https://<host>/oauth/ to http://127.0.0.1:<port>`, `internal/install/public.go` and the method `Tell` of
  the installer's screen, which only that line used, are deleted.
- **BREAKING** The variables `DUQ_PUBLIC_URL`, `DUQ_PUBLIC_HOST`, `DUQ_PUBLIC_EDGE`, `DUQ_PUBLIC_PORT` and
  `DUQ_PUBLIC_ADDR` are deleted; `.env` loses them at the next run of the installer by the rule it already has.
- **BREAKING** The service `edge` and the profile `edge` leave `deploy/compose.yaml`, with the network `edge` and the
  volume `edge-data`; the core publishes no public port. No Caddy remains in the repository. The installer starts the
  stack with `--remove-orphans`, so an upgrade removes the container of `edge`.
- **BREAKING** The core's public listener and its routes (`internal/api/public.go`, `api.Public`, `api.SignIns`)
  are deleted; `internal/api` serves `GET /health` and `GET /nodes/{name}` only.
- `internal/publicaddress` is deleted; its rule, `https://<host>` without a path, becomes the type
  `environment.Origin`, which the core reads `DUQ_HUB_URL` with.
- The answer `<title> asks for a sign-in. Duq needs a public address for it: run the install command again and give
  one.` and its branch in the manager are deleted: every installation can sign in.
- The manager's sign-ins keep no table of states: `SignIns.Authorize`, `SignIns.Refuse` and the type `callback` are
  deleted; the port `connectors.Return` (one method, `Await`) is how a sign-in takes what the authorization server
  sent, and the new package `internal/connectors/hub`, the client of the hub, implements it for the core.
- `README.md`, `AGENTS.md` and `docs/architecture.md` describe one install path without an address, and the hub as an
  outside system the core calls.

## Decisions for the lead

The lead decided each point on 22.12.2026, and the owner narrowed the scope the same day; the deltas are written by
those decisions.

- **a) The name and the real address of the hub.** Decided: the variable `DUQ_HUB_URL`; the package of its client
  `internal/connectors/hub`, beside the other clients of the connectors (`mcp`, `registry`). The default of
  `DUQ_HUB_URL` in `deploy/.env.example` is the product's site, the address every installation uses, as the Telegram
  API's address in the same file; it is written there and only there.
- **b) How an installation waits.** Decided: one request per sign-in, held open by the hub until the browser
  returns or the installation's own time of the sign-in (`DUQ_CONNECTORS_SIGNIN_TIMEOUT`) ends, its headers sent at
  once so that the core gives the link only after the hub holds its `state`. Alternative: repeated short requests as
  in RFC 8628 §3.5 (`authorization_pending`, an interval); rejected because it needs an interval, a store of an
  outcome that arrived between two requests and its lifetime, and it is polling, which `A-18` forbids. A request cut
  by the network or a restart of the hub ends the sign-in as Duq's failure, told to the owner by the model
  (`connector-outcome`); nothing retries.
- **c) The hub's own bounds, its program and its stack.** Decided by the owner: the hub is a separate service in a
  repository of its own, not in this repository and not in the image a user downloads. Nothing of its server, its
  configuration or its deployment is part of this change.
- **d) Where the hub runs.** At the project's site, behind the site's web server, run by the project's operator; how
  is the separate repository's.
- **e) Grants kept under the old client.** A grant kept before this change holds the `client_id` of the installation's
  old address. Decided: no migration. Its token is renewed with the kept `client_id` as long as the authorization
  server accepts it; when it refuses, the server answers 401 and Duq asks for a sign-in again, now through the hub.
- **f) The documents of the architecture.** Decided: `docs/architecture.md` names the hub as an outside system the
  core calls, as Telegram, and no process of this repository; `A-24` (Duq is one process) and `A-18` are kept, since
  one wait per sign-in is an event delivered on one request, not polling.
- **g) The container of `edge` on an upgraded installation.** `duq install` starts the stack with
  `up -d --wait`, which leaves a container of a service the new `compose.yaml` no longer names running: Caddy would
  keep the ports 80 and 443. Decided: `up -d --wait --remove-orphans`, Docker Compose's own option ("Remove
  containers for services not defined in the Compose file"). Alternative: the operator of each such installation
  removes it by hand; rejected, since every installation upgrades by the install command alone.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `connector-sign-in`: the client and the redirect address are the hub's; the core takes the outcome from the hub,
  whose wire form is what the core expects of it; no public listener, no empty address, no table of states; the
  configuration `DUQ_HUB_URL`.
- `install`: no question, line or variable of a public address; no service `edge`; `--remove-orphans`; the screen has
  no `Tell`; `internal/publicaddress` is gone.
- `foundation`: the stack has no `edge` and no public port; the core reads no public address and listens on two
  addresses; `internal/api` serves the core's two routes.
- `architecture`: the callback of a sign-in is the hub's; the installer's ports without the order of the address's
  answers.

## Requirements of open changes this change builds on

`connector-outcome`, `pipeline-trust` and `ports-true` (merged, not archived) and `connector-faults` are archived
before this change. `pipeline-trust` already reads no `DUQ_PUBLIC_PORT` in `The variables the installer reads and where its
commands work`, which this change leaves as it is.

| Capability | Requirement | Latest text in |
|---|---|---|
| `connector-sign-in` | `Duq signs in to a server that asks for OAuth` | `connector-outcome` (MODIFIED) |
| `connector-sign-in` | `A sign-in link is good for a bounded time` | `connector-outcome` (MODIFIED) |
| `connector-sign-in` | `The sign-ins under way are one value of the manager` | `connector-outcome` (MODIFIED) |
| `architecture` | `The callback of a sign-in is the HTTP adapter's` | `connector-outcome` (MODIFIED) |
| `install` | `The packages internal/provision and internal/publicaddress` | `ports-true` (MODIFIED) |

Every other requirement is written from `openspec/specs/`. The code this change is written on is `master` with
`connector-outcome` implemented: the notice of a sign-in's end, `connectors.RefusalError`, the callback that passes
the error and its description unchanged.

## What is stored

- The core: nothing new. No table, no migration, no secret. A sign-in under way stays in the core's memory.
- `.env` of an installation loses `DUQ_PUBLIC_URL`, `DUQ_PUBLIC_HOST`, `DUQ_PUBLIC_EDGE` and `DUQ_PUBLIC_PORT` and
  gains `DUQ_HUB_URL`. The volume `edge-data` of an installation is no longer named.

## What is deliberately absent

- The hub's server, its configuration, its stack and its deployment: a separate repository's (decision c).
- Copying an address from the browser by hand, an installation behind another web server, a second path of any kind
  (rejected by the owner).
- Any question, offered default or check of an address in the installer.
- An account, a registration or a key of an installation at the hub: who may take an outcome is decided by the
  `state` alone (see `design.md`, D-3).
- A retry of a wait, a reconnection, a polling interval.
- A pre-registered client of the project for servers that accept no Client ID Metadata Document and no dynamic
  registration: such servers stay unsupported, as today (`design.md`, D-6).

## Impact

Code: new `internal/connectors/hub`; `internal/connectors` (`Return`, `ErrReturn`, `ClientDocument` of the hub),
`internal/connectors/manager` (`signin.go`, `manager.go`, `vault.go`, `provider.go`),
`internal/connectors/connectorstest` (the return in memory), `internal/environment` (`Origin`), `internal/api`
(`public.go` deleted), `cmd/duq` (`core.go`), `internal/install` (`public.go` deleted, `config.go`, `install.go`,
`engine.go` with `--remove-orphans`, `switch.go`, `ports.go`), `internal/install/screen` (`Tell` deleted),
`internal/publicaddress` (deleted), `deploy/compose.yaml`, `deploy/.env.example`, `.golangci.yaml` (the rule of the
new package, the deleted one, `internal/api`, `internal/install`, `cmd/duq`), the tests of those packages,
`test/compose`, `test/integration/core_test.go`, `README.md`, `AGENTS.md`, `docs/architecture.md`.

Dependencies: none added, none removed.

The owner observes: the install command asks nothing about an address; an installation on a machine without a public
address signs in to an MCP server from the chat, once the hub runs at the project's site; after the sign-in the
browser shows the hub's page, and Duq tells the outcome in the chat.
