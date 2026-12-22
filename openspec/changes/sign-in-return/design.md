## Context

A sign-in to a connected MCP server today (`master`, `connector-outcome` implemented):

- `Manager.begin` starts the goroutine `Manager.signIn`; the SDK's `auth.AuthorizationCodeHandler`
  (`github.com/modelcontextprotocol/go-sdk` v1.9.1, `auth/authorization_code.go`) makes the PKCE verifier
  (`oauth2.GenerateVerifier`, 32 random bytes) and the `state` (`crypto/rand.Text()`, 26 characters, 128 bits), builds
  the authorization link and calls `AuthorizationCodeFetcher`; `mcp.Client.handler` calls the manager's
  `connectors.Fetch`, `SignIns.fetch(p)`, which records the `state` in `SignIns.states`, gives the request that began
  the sign-in the link (`p.give`), and waits on a channel.
- The core's public listener (`DUQ_PUBLIC_ADDR`) serves `api.Public`: `GET /oauth/client.json`, the document of
  `connectors.ClientDocument(DUQ_PUBLIC_URL)`, and `GET /oauth/callback`, which calls `SignIns.Authorize` or
  `SignIns.Refuse` with the query; the waiting `fetch` returns, and the SDK checks the `state` and the `iss`
  (RFC 9207) and exchanges the code with the verifier.
- The end of a sign-in whose link was given is a notice the model answers (`connector-outcome`); a failure of Duq's
  own part is `Duq failed while signing in to "<title>": <cause>`, told when the error carries `errStore`
  (`apart` in `vault.go`).
- Without `DUQ_PUBLIC_URL` `Manager.unauthorized` answers that Duq needs a public address.

The owner's decision (proposal, Why) moves the redirect address of every installation to one site of the project.
The browser cannot reach an installation, and an installation offers nothing to the outside: the installation must
take what the browser brought to the site by a request it opens itself.

## Goals / Non-Goals

**Goals:** one redirect address and one client document for every installation; an installation with no inbound
connection at all; the code exchanged only by the installation that holds the verifier.

**Non-Goals:** the hub itself (its server, configuration, stack and deployment), which is a separate service in a
repository of its own (proposal, decision c); servers that need a pre-registered client.

## Decisions

### D-1 The hub is an outside system; its client is `internal/connectors/hub`

The hub is the project's site. This repository neither builds nor runs it, and the image a user downloads holds no
program of it: the core calls it, as it calls Telegram. What the core needs of it is three addresses of
`DUQ_HUB_URL`: `/oauth/client.json` (Duq's Client ID Metadata Document, which the authorization server fetches),
`/oauth/callback` (the redirect address, where the browser returns) and `/oauth/outcome` (where the core waits). The
first two are only named by the core, in the client document and in a registration; the third is the one the core
requests (D-2).

`internal/connectors/hub` is the core's client of the hub: `Client`, `NewClient(transport, url, bodyLimit)`,
implementing `connectors.Return`, and the wire form of a wait (`OutcomePath`, the form field, the JSON object of an
outcome) in one place. It sits beside `internal/connectors/mcp` and `internal/connectors/registry`, the other clients
of the connectors, imports the standard library and `internal/connectors`, and is imported only by `cmd/duq`.
Alternative, a package that holds the client and the hub's server together: rejected by the owner, since the server
is not this repository's.

### D-2 One request per sign-in, its headers first

The core's `fetch` of a sign-in calls `Return.Await(ctx, state, ready)`; `hub.Client.Await`:

1. sends `POST <DUQ_HUB_URL>/oauth/outcome` with `state=<state>`, in the sign-in's context, through the core's
   transport of the connectors (`outside.go`, whose dialer refuses an address that is not public);
2. on a status other than 200 returns an error that wraps `connectors.ErrReturn` and names the status;
3. on 200 calls `ready`, which gives the request that began the sign-in its link, and reads one JSON object from the
   body, at most `DUQ_CONNECTORS_BODY_LIMIT` bytes (`io.LimitReader`);
4. returns `connectors.RefusalError{Code: error, Description: error_description}` when the object's `error` is not
   empty, and otherwise `connectors.Authorization{Code, State, Iss}`;
5. returns the context's error when the context ended, and otherwise wraps `connectors.ErrReturn` around a failure
   of the transport or a body that ended without a whole object.

What the core expects of the hub (`connector-sign-in`, `What the core expects of the hub`): on
`POST /oauth/outcome` with a non-empty `state`, 409 when a wait for the same `state` is under way and 503 when the
hub holds no more waits; otherwise the status 200 with `Content-Type: application/json` and the headers sent at
once, then, on the callback of that `state`, one JSON object with `code`, `state` and `iss`, or `error` and
`error_description`, as the authorization server sent them, each empty member left out. An empty `state` is 400. The
end of the request ends the wait.

Why the headers first: the link is given only after the hub holds the `state`, so a browser can never return before
its wait exists, and the hub needs no store of an outcome nobody waits for.

Why one request: the sign-in already has one bound, `DUQ_CONNECTORS_SIGNIN_TIMEOUT`, and its context; the request
lives in it and ends with it. RFC 8628 (§3.4, §3.5) polls the token endpoint with an interval and
`authorization_pending` because a device may not hold a connection; Duq's core can, and repeated requests would need
an interval, a store of an outcome between two requests and its lifetime (decision b of the proposal). This is the
long-held request `A-18` allows by its design being named here: the answer is the event itself.

The bound of the time before a link (`DUQ_CONNECTORS_TIMEOUT`, `SignInStart`) covers the hub's headers: a hub that
does not answer in it ends the sign-in as one that did not start in time, as today.

### D-3 Who may take an outcome, and what an attacker gains

- **The first wait for a `state` is the only one.** The `state` is known only to the installation until the link is
  given, and the link is given only after the hub answered the wait's headers; a second wait for a `state` under way
  is 409. Nobody but the installation can therefore wait for its outcome. No account, key or registration of an
  installation exists at the hub.
- **The `state` is unguessable.** The SDK makes it by `crypto/rand.Text()`, 128 bits.
- **What the hub sees:** the one-time authorization `code`, the `state`, the `iss`, or the service's error, as it
  passes from the callback to the waiting response. The `code` is bound to the PKCE challenge
  (RFC 7636 §4.2, S256); the verifier never leaves the installation and is sent only to the token endpoint, over TLS.
  An attacker who reads the hub's memory, or the code in the browser's history or a `Referer` (RFC 9700 §4.2, §4.3),
  cannot redeem the code (RFC 7636 §1; RFC 8252 §8.1; RFC 9700 §4.2.4), and a code of its own injected through the
  callback fails the installation's exchange, since it is bound to another challenge (RFC 9700 §4.5.3.1). What such an
  attacker can do is end one sign-in under way, by answering its wait with a wrong outcome or by taking the callback
  first: the owner is told and asks again. No token ever passes the hub: the token endpoint answers the installation.
- **Mix-up** (RFC 9700 §4.4): one redirect address for all authorization servers, as one per installation was before;
  the SDK checks `iss` when the authorization server advertises RFC 9207, as before. Unchanged.

### D-4 The core's side

- `internal/connectors` gains the port `Return` with one method,
  `Await(ctx context.Context, state string, ready func()) (Authorization, error)`, and the error `ErrReturn`, whose
  text is `the return of the sign-in failed`. `ClientPath`, `CallbackPath` and `ClientDocument` stay there, with the
  argument named for the hub's address; `internal/connectors/hub` adds `OutcomePath`.
- `manager.Dependencies` gains `Return`; `manager.Config.PublicURL` becomes `HubURL`, given to `ClientDocument`.
  `SignIns` loses `states`, `callback`, `take`, `Authorize`, `Refuse` and `signIn.states`; `end` forgets the sign-in
  of the connector only. The fetch of a sign-in, a method of the manager, is
  `m.ret.Await(ctx, state, func() { p.give(link, "", nil) })`.
- `apart` treats an error that carries `connectors.ErrReturn`, like one that carries `errStore`, as the core's error:
  with a link given, the notice is `Duq failed while signing in to "<title>": <cause>`; before a link, it is the
  error of the request that began the sign-in. A context ended by the sign-in's time stays the server's side and is
  told as today (`signInEnd`).
- `Manager.unauthorized` and its text are deleted: a server that answers 401 always begins a sign-in.
- The removal of a connector cancels the sign-in's context, which ends the wait's request, as `A removed connector
  keeps no token` of `connector-hardening` states.
- `connectorstest` gains `Return`, the return in memory: `Await` records the `state`, calls `ready` and waits;
  `Authorize(state, a)` and `Refuse(state, code, description)` hand it an outcome once and report whether a wait of
  that `state` was under way; `Fail(state, err)` ends it with `err`, as a hub that cuts it, and the field `Refused`
  ends every wait before it is held, as a hub that refuses it. The manager's tests use it where they called
  `SignIns.Authorize` and `Refuse`.

### D-5 Configuration

- The core: `DUQ_HUB_URL`, of the type `environment.Origin` (`https://<host>` without a path, a query or a fragment;
  the rule of `publicaddress.Valid`, moved), required and not empty, read in `ConnectorsConfig`. Deleted:
  `PublicConfig`, `publicURL`, `DUQ_PUBLIC_URL`, `DUQ_PUBLIC_ADDR`, the third listener of `listen` and
  `addresses.public`.
- `deploy/.env.example`: `DUQ_HUB_URL` set to the product's site with the comment "Address of the project's hub, where the
  owner's browser returns after a sign-in to an MCP server and where Duq takes its outcome.", and no `DUQ_PUBLIC_*`.
  `deploy/compose.yaml` passes `DUQ_HUB_URL: ${DUQ_HUB_URL:?}` to the core.
- `deploy/.env.example` holds `DUQ_HUB_URL` set to the product's site, the one place that address is
  written (the lead's decision a); every example of specs, tests and documents is `https://duq.example`. The rule of
  `AGENTS.md` that no file holds a real hostname names this value as its one exception: the one value every
  installation takes as it is.

### D-6 Dynamic registration and pre-registered clients

- **Client ID Metadata Document:** every installation presents the one `client_id` `<hub>/oauth/client.json`; the
  authorization server fetches it from the hub and checks `redirect_uri` against it (MCP authorization, "Client ID
  Metadata Documents"). Consent remembered by a service for the client `Duq` is the same client for every
  installation; each owner still signs in with the owner's own account.
- **Dynamic registration** (RFC 7591): each installation still registers its own client with the authorization
  server, now with `redirect_uris` `["<hub>/oauth/callback"]`. Nothing else changes; the registration is the
  installation's outgoing request, as before.
- **Pre-registered redirect addresses:** a service that accepts neither (GitHub OAuth apps, for instance) needs a
  client the project registers by hand with its redirect address. One redirect address for all installations makes
  that possible later, but such a client's secret could not be given to open-source installations, and the SDK
  configuration Duq uses has no such client: unchanged, unsupported, and not part of this change.

### D-7 An upgrade removes the service `edge`

`duq install` starts the stack today with `docker compose up -d --wait` (`internal/install/engine.go`); Docker Compose
leaves running, and only warns about, a container of a service the new `compose.yaml` no longer names. An
installation that ran `edge` would keep Caddy on the ports 80 and 443 after the upgrade. The installer's command
becomes `up -d --wait --remove-orphans`, Compose's own option (docs.docker.com/reference/cli/docker/compose/up). No
code of migration is written.

## Structure

Packages, what each imports, and who imports it; `.golangci.yaml` gains a strict rule for the new package and loses
the rule of `internal/publicaddress`:

- `internal/connectors/hub` (new): `Client` (`NewClient(transport http.RoundTripper, url string, bodyLimit int64)`)
  implementing `connectors.Return`; `OutcomePath`; the JSON object of an outcome. Imports the standard library and
  `internal/connectors`; imported only by `cmd/duq`.
- `internal/connectors`: `Return`, `ErrReturn`; `ClientDocument(hubURL)`. Standard library and `internal/tools`.
- `internal/connectors/manager`: `Dependencies.Return`, `Config.HubURL`, the fetch through `Return`, `apart` with
  `ErrReturn`; `unauthorized` deleted; `SignIns` without states. Imports unchanged.
- `internal/connectors/connectorstest`: `Return` in memory.
- `internal/api`: `public.go` and its tests deleted; `api.go` without the public routes; it no longer imports
  `internal/connectors`.
- `internal/environment`: the type `Origin`.
- `internal/publicaddress`: deleted.
- `cmd/duq`: `core.go` reads `DUQ_HUB_URL`, builds `hub.NewClient(p.open.connectors, url, BodyLimit)` into the
  manager's `Dependencies`, listens on two addresses; `api.Public` and `publicaddress` are no longer imported.
- `internal/install`: `public.go` and `public_test.go` deleted; `keyPublicURL`, `keyPublicHost`, `keyPublicEdge`,
  `keyPublicPort` deleted from `config.go`; `placement.profiles` takes the engine only; `Dialogue.Tell` deleted from
  `ports.go`; `internal/publicaddress` no longer imported.
- `internal/install/screen`: `Plain.Tell` and `Styled.Tell` deleted.
- `deploy/compose.yaml`, `deploy/.env.example` (D-5, D-7).

Libraries: the standard library only (`net/http`, `encoding/json`, `io`). Read: the SDK's
`auth/authorization_code.go` v1.9.1 in the module cache (`state`, verifier, `iss`).

## Sources

- MCP authorization, revision 2025-11-25 (modelcontextprotocol.io/specification/2025-11-25/basic/authorization):
  "Client ID Metadata Documents" (the `client_id` an https URL with a path, `redirect_uris` checked against the
  document), "Dynamic Client Registration", "Authorization Code Protection" (PKCE, S256), "Open Redirection" (exact
  redirect URIs, `state`).
- draft-ietf-oauth-client-id-metadata-document-00, which that revision cites.
- RFC 7636 §1, §4.1, §4.2, §7.1 (PKCE: an intercepted code cannot be redeemed without the verifier).
- RFC 8252 §7, §8.1 (redirect options of a native client; PKCE against an intercepted code).
- RFC 9700 §2.1, §4.2, §4.2.4, §4.3, §4.4, §4.5.3.1 (code leakage, single-use codes, mix-up and `iss`, PKCE against
  code injection).
- RFC 8628 §3.4, §3.5 (the device flow's polling, the alternative not taken).
- Claude's connectors use one redirect address for every user, `https://claude.ai/api/mcp/auth_callback`
  (claude.com/docs/connectors/building/authentication); ChatGPT uses
  `https://chatgpt.com/connector_platform_oauth_redirect` for an authorization server that returns RFC 9207 `iss`,
  and a per-connection address otherwise (developers.openai.com/plugins/build/auth). Both keep the sign-in on the
  service that owns the redirect address; Duq's hub hands the code on to the installation that holds the verifier.
- Home Assistant's integrations register `https://my.home-assistant.io/redirect/oauth`, one address for every
  instance; that page sends the browser on to the instance's own address kept in the browser, so the browser must
  reach the instance. Duq's installation is reached by nobody, so the installation fetches instead.

## Risks / Trade-offs

- [The hub is a single point every sign-in passes] → Its failure ends the sign-ins under way as Duq's failure, told by
  the model; kept grants and their renewals never pass the hub.
- [A wait cut by a proxy, the network or a restart of the hub] → The sign-in ends as Duq's failure; nothing retries;
  the owner asks again.
- [The hub sees authorization codes] → Useless without the verifier (D-3).
- [The page says `Signed in` before the installation exchanged the code] → As before this change; the outcome of the
  exchange reaches the owner as the model's answer.
- [A grant kept under the old address's client is refused at its renewal] → Duq asks for a sign-in again (decision e).
- [The hub is not running at the product's site when an installation upgrades] → Every sign-in of that installation
  fails as Duq's failure until it runs; the Migration Plan starts the hub first.

## Migration Plan

1. The hub runs at the product's site, from its own repository, and `https://<the site>/oauth/client.json` answers
   from another machine.
2. The change is merged; the pipeline deploys production; the installer drops `DUQ_PUBLIC_*` from `.env` and adds
   `DUQ_HUB_URL`, and starts the stack with `up -d --wait --remove-orphans` (D-7), which removes the container of
   `edge` an installation that served its address itself still runs.
3. Rollback: the previous release; its `.env` questions ask for the public address again.
