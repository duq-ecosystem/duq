## Why

Most popular MCP servers — Notion, Linear, Sentry, Atlassian and others — let a client in only after an OAuth
sign-in in a browser. Duq connects servers without a sign-in and servers with a key; a server that answers 401 gets
`asks for a sign-in Duq cannot do yet`. The MCP authorization specification returns the owner's browser to an
address of the client, so an installation needs a public HTTPS address; the owner's decision is that it is a public
domain of the installation.

## What Changes

- The installer asks for the public address of Duq, which may be left empty, and whether Duq serves it itself.
  When it does, the stack runs Caddy, which takes the ports 80 and 443 and obtains the certificate; otherwise the
  owner's own web server forwards the address to a local port the installer names.
- The core serves, on a port of its own, the two public routes of the sign-in and nothing else.
- A server that answers 401 at the connection gets a sign-in: Duq answers with a link, the owner signs in in the
  browser, and Duq finishes the connection and tells the owner.
- The sign-in is kept in the store of secrets, renewed with its refresh token, and deleted with the connector.
- A server whose sign-in ended gets a new link in the result of the call.
- A kept connector that is not connected is gone on with when the owner asks to connect it again.
- New dependency: `golang.org/x/oauth2`, direct (it is in `go.mod` already, indirect, through the MCP SDK). New
  image: Caddy 2.

## What is stored

- The secret `oauth/<name>` of the store of secrets: the client the authorization server knows Duq as, the token
  endpoint, and the token with its refresh token, as one JSON object. It exists because a sign-in must outlive a
  restart, and it is a secret.
- The volume `edge-data` of Caddy: its certificates.
- A sign-in that is under way — its state and its PKCE verifier — is kept in the core's memory only: a restart ends
  it, and the owner asks to connect again.

## What is deliberately absent

- A client registered in advance with a service (GitHub, Slack, Asana, HubSpot): each needs an application the owner
  creates at the service; a capability of its own.
- A sign-in over the SSE transport: the MCP SDK signs in over streamable HTTP only.
- A sign-in without a public address, by pasting the returned address into the chat.
- A page of Duq beyond the two lines the browser shows after the sign-in.

## Capabilities

### New Capabilities

- `connector-sign-in`: the OAuth sign-in to a connected MCP server from the chat, and the public address it needs.

### Modified Capabilities

- `external-connectors`: what a server that asks for a sign-in is told, and connecting a kept connector again.
- `install`: the installer asks for the public address and who serves it.

## Impact

- `internal/connectors` (`manager.go`, a new `signin.go`), `internal/connectors/mcp`, `cmd/duq` (the public
  listener, the configuration), `internal/agent` (telling the owner), `internal/install`, `deploy/compose.yaml`,
  `deploy/.env.example`, `test/compose`, `docs/architecture.md`, `docs/capabilities.md`, `AGENTS.md`, `README.md`.
