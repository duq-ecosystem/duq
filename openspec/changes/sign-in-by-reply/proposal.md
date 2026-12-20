## Why

`connector-sign-in` made Duq need a public address — a domain, a certificate, the ports 80 and 443, a web server in
the stack — for one thing only: to receive the browser's return after the owner signs in to an MCP server. The
project owner rejects that weight for so small a job, and an owner without a domain could not sign in at all.

The MCP authorization specification allows a return address on `localhost`, and the authorization servers of Notion,
Linear and Sentry register a client with one (verified). OpenClaw, Claude Code, Hermes and OpenCode finish a sign-in
from another device this way: the browser is sent to an address on the loopback, where nothing answers, and the
user gives the assistant the address the browser ended at. Duq does the same, for everybody, and has no public
address.

## What Changes

- **BREAKING** The public address is removed: the installer's two questions, `DUQ_PUBLIC_URL`, `DUQ_PUBLIC_HOST`,
  `DUQ_PUBLIC_EDGE`, `DUQ_PUBLIC_PORT`, `DUQ_PUBLIC_ADDR`, the service `edge` (Caddy), the core's public listener,
  `GET /oauth/client.json` and `GET /oauth/callback`.
- A server that asks for a sign-in makes Duq send the owner a question with the link. After the owner allows the
  access, the browser shows a page that does not open; the owner copies its address and answers Duq's question with
  it. The answer goes past the model and the journal, and the connection is finished.
- Duq registers itself with the authorization server dynamically, with the return address
  `DUQ_CONNECTORS_SIGNIN_REDIRECT`.

## What is stored

Nothing new. A sign-in under way stays in the core's memory, as before, now with the identifier of its question.
`.env` loses the five variables above and gains `DUQ_CONNECTORS_SIGNIN_REDIRECT`.

## What is deliberately absent

- Any public address, listener or web server of Duq.
- A Client ID Metadata Document: it has to be served at a public HTTPS address. A server whose authorization server
  registers no client dynamically is told as one Duq cannot sign in to.
- A migration: the one installation with a public address is the project's own; its web server's site and
  certificate for that address are removed by hand at the deployment.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `connector-sign-in`: the sign-in is finished by the owner's answer; the public listener is removed.
- `install`: the two requirements of the public address are removed.

## Impact

- Depends on `key-by-reply`: the port `channel.Questions` and `Inbound.ReplyTo`.
- `internal/connectors` (`signin.go`, `Manager`), `internal/connectors/mcp` (`oauth.go`), `internal/agent`,
  `cmd/duq` (`public.go` deleted), `internal/install` (`public.go` deleted, `config.go`), `deploy/compose.yaml`,
  `deploy/.env.example`, `test/compose`, `test/integration`.
- `docs/architecture.md`, `AGENTS.md`, `README.md`.
- No new dependency; the mirror of Caddy's image is no longer used.
