## Why

The owner decided on 22.12.2026 that the return of an OAuth sign-in to an MCP server goes through the project's own
site, one path for every installation: after the owner signs in at the service, the browser returns to the project's
site, and each installation itself fetches the outcome of its own sign-in from the site by an outgoing request. An
installation then needs no domain, no public IP address, no open port, no certificate and no Caddy, and the install
command asks what it asked in the first versions: the channel, the channel's credential, the engine when it is not
given, the engine's sign-in, the pairing. Later the owner added: "let everything go through our site; in the future it
becomes the hub of Duq's agents". This change builds the site's program with the return of a sign-in as its first and
only function.

Today every installation is its own redirect address: the installer asks `Public address of Duq` and
`Does Duq serve this address itself?`, prints `Forward … to …`, runs the service `edge` (Caddy) on the ports 80 and
443, and the core serves `GET /oauth/client.json` and `GET /oauth/callback` on a public listener. An installation
without an address cannot sign in at all.

## What Changes

- **New process: the hub.** `duq-hub`, a program of this repository built into the same image as `duq` and
  `duq-node`, which the project runs at its site, `https://duq.example` in every example. It serves exactly three
  routes: Duq's Client ID Metadata Document `GET /oauth/client.json` for every installation, the redirect address
  `GET /oauth/callback` with the page the owner sees, and `POST /oauth/outcome`, where an installation waits for the
  outcome of its own sign-in. It keeps only the waits under way, in memory; it has no database and no table.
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
  volume `edge-data`; the core publishes no public port. No Caddy remains in the repository.
- **BREAKING** The core's public listener and its routes (`internal/api/public.go`, `api.Public`, `api.SignIns`)
  are deleted; `internal/api` serves `GET /health` and `GET /nodes/{name}` only.
- `internal/publicaddress` is deleted; its rule, `https://<host>` without a path, becomes the type
  `environment.Origin`, which the core and the hub read `DUQ_HUB_URL` with.
- The answer `<title> asks for a sign-in. Duq needs a public address for it: run the install command again and give
  one.` and its branch in the manager are deleted: every installation can sign in.
- The manager's sign-ins keep no table of states: `SignIns.Authorize`, `SignIns.Refuse` and the type `callback` are
  deleted; the port `connectors.Return` (one method, `Await`) is how a sign-in takes what the authorization server
  sent, and `internal/hub` implements it for the core.
- `README.md`, `AGENTS.md` and `docs/architecture.md` describe one install path without an address, and the hub as
  the process `P-6`.

## Decisions for the lead

The lead decided each point on 22.12.2026; the deltas are written by those decisions.

- **a) The name and the real address of the site's program.** The owner called the site the future hub of Duq's
  agents. Decided: `cmd/duq-hub`, `internal/hub`, the variable `DUQ_HUB_URL`, the process `P-6` "hub". The default of
  `DUQ_HUB_URL` in `deploy/.env.example` is the product's site, the address every installation
  uses, as the Telegram API's address in the same file; it is written there and only there.
- **b) How an installation waits.** Decided: one request per sign-in, held open by the hub until the browser
  returns or the installation's own time of the sign-in (`DUQ_CONNECTORS_SIGNIN_TIMEOUT`) ends, its headers sent at
  once so that the core gives the link only after the hub holds its `state`. Alternative: repeated short requests as
  in RFC 8628 §3.5 (`authorization_pending`, an interval); rejected here because it needs an interval, a store of an
  outcome that arrived between two requests and its lifetime, and it is polling, which `A-18` forbids. A request cut
  by the network or a restart of the hub ends the sign-in as Duq's failure, told to the owner by the model
  (`connector-outcome`); nothing retries.
- **c) The two bounds of a public server.** The hub is reachable by anybody. Decided: `DUQ_HUB_WAITERS`, the most
  waits held at once (beyond it `503`), and `DUQ_HUB_HEADER_TIMEOUT`, the seconds a request may take to send its
  headers (`http.Server.ReadHeaderTimeout`). Without them one client holds the hub's memory and connections without
  bound. No rate limit, no per-address limit, no limit of a wait's duration: none was decided, and a wait ends with
  its request.
- **d) Where the hub runs and how it is updated.** Decided: the same image; `deploy/hub/compose.yaml` runs the
  service `hub` alone, published on `127.0.0.1:${DUQ_HUB_PORT}`; the certificate and the ports 80 and 443 of the site
  are the site's web server's, which the project's operator runs and which forwards `/oauth/` of the site to that
  port. No Caddy anywhere in the repository: the project runs the hub once, on a machine that already has a web
  server, and a second way to run it is not built. The operator starts and upgrades it with
  `docker compose --file deploy/hub/compose.yaml --env-file <file> up -d --wait`. No step of the pipeline.
- **e) Grants kept under the old client.** A grant kept before this change holds the `client_id` of the installation's
  old address. Decided: no migration. Its token is renewed with the kept `client_id` as long as the authorization
  server accepts it; when it refuses, the server answers 401 and Duq asks for a sign-in again, now through the hub.
- **f) The documents of the architecture.** The hub is a process outside every installation. Decided: `P-6` in
  `docs/architecture.md`, run by the project, holding no key and no state of an installation; `A-9` names the hub's
  stack beside `deploy/compose.yaml`; `A-24` (Duq is one process) is kept, since the hub is no part of an
  installation's Duq; `A-18` is kept, since one wait per sign-in is an event delivered on one request, not polling.

- **g) The container of `edge` on an upgraded installation.** `duq install` starts the stack with
  `up -d --wait`, which leaves a container of a service the new `compose.yaml` no longer names running: Caddy would
  keep the ports 80 and 443. Decided: `up -d --wait --remove-orphans`, Docker Compose's own option ("Remove
  containers for services not defined in the Compose file"). Alternative: the operator of each such installation
  removes it by hand; rejected, since every installation upgrades by the install command alone.

## Capabilities

### New Capabilities

- `hub`: the project's hub, `duq-hub`: what it serves, what it keeps, its configuration, how it is built and run.

### Modified Capabilities

- `connector-sign-in`: the client and the redirect address are the hub's; the core takes the outcome from the hub;
  no public listener, no empty address, no table of states; the configuration `DUQ_HUB_URL`.
- `install`: no question, line or variable of a public address; no service `edge`; the screen has no `Tell`;
  `internal/publicaddress` is gone.
- `foundation`: the stack has no `edge` and no public port; the core reads no public address and listens on two
  addresses; `internal/api` serves the core's two routes; the image holds `duq-hub`.
- `architecture`: the callback of a sign-in is the hub's; the installer's ports without the order of the address's
  answers.

## Requirements of open changes this change builds on

`connector-outcome` and `pipeline-trust` (merged, not archived) and `connector-faults` are archived before this
change. `pipeline-trust` already reads no `DUQ_PUBLIC_PORT` in `The variables the installer reads and where its
commands work`, which this change leaves as it is.

| Capability | Requirement | Latest text in |
|---|---|---|
| `connector-sign-in` | `Duq signs in to a server that asks for OAuth` | `connector-outcome` (MODIFIED) |
| `connector-sign-in` | `A sign-in link is good for a bounded time` | `connector-outcome` (MODIFIED) |
| `connector-sign-in` | `The sign-ins under way are one value of the manager` | `connector-outcome` (MODIFIED) |
| `architecture` | `The callback of a sign-in is the HTTP adapter's` | `connector-outcome` (MODIFIED) |

Every other requirement is written from `openspec/specs/`. The code this change is written on is `master` with
`connector-outcome` implemented: the notice of a sign-in's end, `connectors.RefusalError`, the callback that passes
the error and its description unchanged.

## What is stored

- The core: nothing new. No table, no migration, no secret. A sign-in under way stays in the core's memory.
- The hub: no database, no file, no table. In memory, while a wait is under way, the SHA-256 of its `state` and the
  channel its outcome is handed over on; the outcome (`code`, `state`, `iss`, or `error`, `error_description`) passes
  from the callback's request to the waiting response and is kept nowhere. A restart of the hub loses the waits under
  way; each such sign-in ends as Duq's failure, and the owner asks again.
- `.env` of an installation loses `DUQ_PUBLIC_URL`, `DUQ_PUBLIC_HOST`, `DUQ_PUBLIC_EDGE` and `DUQ_PUBLIC_PORT` and
  gains `DUQ_HUB_URL`. The volume `edge-data` of an installation is no longer named. The hub's stack has no volume.

## What is deliberately absent

- Copying an address from the browser by hand, an installation behind another web server, a second path of any kind
  (rejected by the owner).
- Any question, offered default or check of an address in the installer.
- An account, a registration or a key of an installation at the hub: who may take an outcome is decided by the
  `state` alone (see `design.md`, D-4).
- A store of an outcome nobody waits for, a lifetime of one, a retry of a wait, a reconnection, a polling interval.
- A log line of the hub that holds a query, a `code` or a `state`.
- Any feature of a hub of agents beyond the return of a sign-in: no accounts, no routing, no API of agents.
- A pre-registered client of the project for servers that accept no Client ID Metadata Document and no dynamic
  registration: such servers stay unsupported, as today (`design.md`, D-8).
- A deployment of the hub by the pipeline, a web server or a certificate of the hub's own (decision d).
- Any address of the hub taken from a request (`Host`, `X-Forwarded-*`): its addresses come from `DUQ_HUB_URL`.

## Impact

Code: new `cmd/duq-hub`, `internal/hub`; `internal/connectors` (`Return`, `ErrReturn`, `ClientDocument` of the hub),
`internal/connectors/manager` (`signin.go`, `manager.go`, `vault.go`), `internal/connectors/connectorstest` (the
return in memory), `internal/environment` (`Origin`), `internal/api` (`public.go` deleted), `cmd/duq` (`core.go`),
`internal/install` (`public.go` deleted, `config.go`, `install.go`, `engine.go` with `--remove-orphans`, `switch.go`,
`ports.go`),
`internal/install/screen` (`Tell` deleted), `internal/publicaddress` (deleted), `Dockerfile`, `deploy/compose.yaml`,
`deploy/.env.example`, new `deploy/hub/compose.yaml`, `deploy/hub/.env.example` and `deploy/hub/README.md`, `.golangci.yaml` (rules of the
new packages, the deleted one, `internal/api`, `internal/install`), the tests of those packages, `test/compose`,
`test/integration/core_test.go`, `README.md`, `AGENTS.md`, `docs/architecture.md`.

Dependencies: none added, none removed.

The owner observes: the install command asks nothing about an address; an installation on a machine without a public
address signs in to an MCP server from the chat; after the sign-in the browser shows the hub's page, and Duq tells
the outcome in the chat.
