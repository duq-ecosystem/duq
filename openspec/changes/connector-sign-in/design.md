## Context

`internal/connectors/mcp.Client` opens one session per call over the SDK's transports, bounded by
`DUQ_CONNECTORS_TIMEOUT`, and returns `ErrUnauthorized` for a 401. `Manager.finish` answers that error with
`<title> asks for a sign-in Duq cannot do yet.` and drops the connector. The core's HTTP server listens on
`DUQ_HTTP_ADDR`, published on `127.0.0.1` only, with `GET /health` and `GET /nodes/{name}`.

The MCP SDK v1.9.1 (`github.com/modelcontextprotocol/go-sdk/auth`) has `AuthorizationCodeHandler`: given a 401 it
reads the protected resource metadata (RFC 9728) and the authorization server metadata (RFC 8414, OIDC), picks the
client — a Client ID Metadata Document, then dynamic registration (RFC 7591) —, builds the authorization URL with
PKCE and the `resource` parameter (RFC 8707), calls the client's `AuthorizationCodeFetcher` with that URL, checks
`state` and `iss` (RFC 9207), and exchanges the code. `StreamableClientTransport.OAuthHandler` takes it;
`SSEClientTransport` has no such field. Its hooks `NewTokenSource` and `InitialTokenSource` let the client keep the
token.

## Goals / Non-Goals

**Goals:** the owner signs in to a server by one link from the chat; the sign-in outlives a restart; the public
surface of Duq is two routes.

**Non-Goals:** a pre-registered client; any other public route; a sign-in that outlives a restart while under way.

## Decisions

### D-1. The public address and its listener

`DUQ_PUBLIC_URL` is the address the owner's browser reaches Duq at: `https://<host>`, without a path, or empty. The
core's configuration refuses any other form. `DUQ_PUBLIC_ADDR` (`:8081` in the stack) is a second HTTP listener of
the core, started whatever `DUQ_PUBLIC_URL` is, with exactly:

- `GET /oauth/client.json` — the Client ID Metadata Document: `client_id` equal to
  `<DUQ_PUBLIC_URL>/oauth/client.json`, `client_name` `Duq`, `redirect_uris` with `<DUQ_PUBLIC_URL>/oauth/callback`,
  `grant_types` `authorization_code` and `refresh_token`, `response_types` `code`,
  `token_endpoint_auth_method` `none`; 404 when `DUQ_PUBLIC_URL` is empty;
- `GET /oauth/callback` — D-4.

`deploy/compose.yaml` publishes it as `127.0.0.1:${DUQ_PUBLIC_PORT}:8081`.

Rejected: the routes on `DUQ_HTTP_ADDR` — a web server that forwards the whole address would publish `/health` and
`/nodes`.

### D-2. Who serves the address

`deploy/compose.yaml` gains the service `edge` in the profile `edge`: the image of Caddy 2, the latest release when
the change is implemented, named as the project's copy with its digest; the command
`caddy reverse-proxy --from <host of DUQ_PUBLIC_URL> --to duq:8081`; the ports `80:80` and `443:443`; the volume
`edge-data` at `/data`; `restart: unless-stopped`. Caddy obtains and renews the certificate itself (ACME).
`DUQ_PUBLIC_HOST`, derived by the installer from `DUQ_PUBLIC_URL`, is what `compose.yaml` gives the command.

The installer (`internal/install`) asks, after the engine's questions:

1. `Public address of Duq` — `https://<domain>`, or empty: `DUQ_PUBLIC_URL`. Its description says the address is
   needed to sign in to MCP servers that ask for it, and that the domain's DNS record must point to this machine.
2. Only when the address is not empty: `Does Duq serve this address itself?` — yes: the profile `edge`; no: the
   installer prints `Forward https://<host>/oauth/ to http://127.0.0.1:<DUQ_PUBLIC_PORT>` and
   `DUQ_PUBLIC_EDGE=false`. The answer is kept as `DUQ_PUBLIC_EDGE` (`true`, `false`).

`COMPOSE_PROFILES` is the engine's profile and, when `DUQ_PUBLIC_EDGE` is `true`, `edge`, joined by a comma.
`duq switch` derives it the same way, by the same function. The first question is asked whenever `.env` holds no address — the variable is absent or
empty — and input that has ended answers it empty: a deployment, which runs the installer with no input, leaves an
installation without an address as it is, and the owner's next run of the installer asks again. The second question
is asked only together with the first. `DUQ_PUBLIC_EDGE` other than `true` or `false` stops the installer and
`duq switch`.

Both HTTP servers of the core are built by one function and have no header timeout: their ports are published on
the loopback only, and a request from outside passes the edge or the owner's web server first. The Client ID
Metadata Document and the metadata of a dynamic registration (D-3) are one value.

Rejected: TLS inside the core (`autocert`) — the core would hold the ports 80 and 443 and the certificate's state.

### D-3. One sign-in

`internal/connectors/signin.go`: `SignIns`, built with the public URL, the sign-in timeout, the store of secrets
and a function `tell(ctx, text)` that sends the owner a text in the default channel. It keeps, in memory, the
sign-ins under way by their `state`.

`Manager`, on `mcp.ErrUnauthorized` from a server:

- `DUQ_PUBLIC_URL` empty → `<title> asks for a sign-in. Duq needs a public address for it: run the install command
  again and give one.`; at a connection the connector is dropped, as today.
- the transport is `sse` → `<title> asks for a sign-in over a transport Duq cannot sign in over.`; dropped at a
  connection.
- otherwise it starts a sign-in and answers with what the sign-in gives first:
  - the authorization URL → `<title> asks for a sign-in. The owner opens: <URL>` (at a call of a tool:
    `<title> asks for a sign-in again. The owner opens: <URL>`);
  - an error before any URL (no metadata, no way to register) → `<title> did not sign in: <error>`; dropped at a
    connection.

A sign-in is one goroutine under a context of `DUQ_CONNECTORS_SIGNIN_TIMEOUT` seconds (600), not of the request
that started it. It reads the server's tools through `mcp.Client.SignIn(ctx, server, handler)`, a session without
the call timeout, whose `auth.AuthorizationCodeHandler` has:

- `ClientIDMetadataDocumentConfig` with `<DUQ_PUBLIC_URL>/oauth/client.json`;
- `DynamicClientRegistrationConfig` with the same metadata as D-1's document;
- `RedirectURL` `<DUQ_PUBLIC_URL>/oauth/callback`; `RequestRefreshToken` true;
- `AuthorizationCodeFetcher`: reads `state` from the URL, registers the sign-in under it, gives the URL to the
  waiting `Manager`, and waits for the callback's result or the context's end;
- `NewTokenSource`: keeps the secret `oauth/<name>` (D-5) and returns its token source.

When the tools are read, a connection is finished as `finish` does today and the owner is told its text; a renewed
sign-in tells `<title> is signed in.`. When the context ends first, the owner is told
`<title> was not signed in to: the link is no longer good. Ask Duq to connect it again.`; any other error tells
`<title> did not sign in: <error>`. A connection that did not finish leaves the connector kept and not connected.

A connector that has a sign-in under way gets no second one: `Manager` answers with the same URL.

The SDK's types stay in `internal/connectors/mcp` (the import rule `mcp-sdk`): `SignIn(ctx, server, fetch)` takes
the fetch, and `Server.OAuth` carries the client's metadata, the kept grant and the function that keeps one. Within
one session the SDK asks for an authorization twice when the first fails (`server/discover`, then `initialize`): a
fetch after one that failed fails at once with the same error. A refusal of the authorization server to renew a
token ends the session as `mcp.ErrUnauthorized`, and the sign-in that follows starts without the kept grant.

`Connect` of a kept connector that is not connected goes on with `finish` instead of answering
`is already connected`. `List` adds `, waits for a sign-in` to a connector that is not connected and waits for no
key.

### D-4. The callback

`GET /oauth/callback` reads `state`, `code`, `iss` and `error`. With a `state` of a sign-in under way it gives the
sign-in the code — or, with `error`, the error `the service refused: <error>` — and answers 200 with the text
`Signed in. Return to the chat with Duq.` or `Not signed in: <error>. Return to the chat with Duq.`. Any other
`state` → 404 `This sign-in link is no longer good. Ask Duq to connect the server again.`. A `state` is taken once.

### D-5. The kept sign-in

The secret `oauth/<name>`: `client_id`, `client_secret` (empty for a public client), `token_url`, `auth_style`, and
the `oauth2.Token`. `Manager.headers` is unchanged; every session of a connector that has the secret is given an
`auth.AuthorizationCodeHandler` whose `InitialTokenSource` is `oauth2.Config.TokenSource` over the kept token,
wrapped so that a token the source renewed is written back to the secret, and whose fetcher returns an error at
once — a 401 then reaches `Manager` as `mcp.ErrUnauthorized` and starts D-3. `drop` deletes the secret with the
connector.

### D-6. Tests

The authorization server and the MCP server of a unit test are handlers behind the test's `http.RoundTripper`, the
MCP one built with the SDK's server and `auth.RequireBearerToken`, as the SDK's own tests do; the callback is called
with `httptest.NewRecorder`; the sign-in timeout passes by the fake clock of `testing/synctest`. `test/compose`
starts the stack with the profile `edge` only to check that the service is defined and Caddy's command parses
(`caddy validate` is not available for `reverse-proxy`; the test runs `docker compose config`).

## Risks / Trade-offs

- A restart ends the sign-ins under way → the owner's link answers 404 with what to do.
- An authorization server that supports neither a Client ID Metadata Document nor dynamic registration → the text
  `did not sign in: …`; a pre-registered client is another capability.
- The public listener is reachable by anyone → it serves a constant document and a callback that acts only on a
  `state` the core made, 128 bits of randomness, once.

## Migration Plan

An installation without the new variables gets them from `.env.example` at the next run of the installer:
`DUQ_PUBLIC_URL` empty, `DUQ_PUBLIC_EDGE=false`, `DUQ_PUBLIC_PORT=8081`, `DUQ_CONNECTORS_SIGNIN_TIMEOUT=600`. On
production the owner's web server forwards `/oauth/` of the installation's domain to the public port.
