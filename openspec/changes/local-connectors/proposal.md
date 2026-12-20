## Why

Duq connects only MCP servers that have an address. About one server of ten in the official MCP Registry has none:
it is published as an npm or PyPI package and speaks over its standard input and output, so it has to be run beside
Duq. Until Duq runs them, "connect any MCP server" is not done; this is the fourth part of the MCP connectors.

Every assistant that runs such servers — Claude Code, Codex, Hermes, OpenClaw, LibreChat — does it the same way:
the MCP SDK's stdio transport starts the server as a child process of the assistant, and the image carries Node.js
and uv for `npx` and `uvx`. Duq already uses the official Go SDK, which has that transport. Duq does the same: the
core starts the server itself.

## What Changes

- The image of the core carries Node.js with `npx` and uv with `uvx`.
- `connectors_search` offers the registry's servers published as a `pypi` or `npm` package that speaks stdio, and
  names the package.
- Connecting such a server keeps its package; the core runs it as a child process by the SDK's `CommandTransport`,
  one process per connected server, started at the first call and again when it has ended.
- The process is given a named set of variables and those of its package, never the core's own.
- A required variable of the package without a value is given by the owner as a server's key is, in the client
  (`client-interface`).

## What is stored

- `connectors` gains `package` (json: the type, the identifier, the version and the arguments of the package, null
  for a server with an address) — what the core starts — and `env` (json array of the names of the variables asked
  from the owner).
- The values of the variables: the secret `connector/<name>`, as a server's headers are.
- The volume `connectors` of the stack holds the caches of npm and uv, so a restart downloads nothing again. It is a
  cache: losing it loses nothing.

## What is deliberately absent

- The node, Docker, a container per server, or any other program that runs servers for Duq (ToolHive, Docker's MCP
  Gateway): no assistant read for this change uses one.
- Packages of the type `oci`: they need Docker. Packages `mcpb`, `nuget`, `cargo`; packages that speak HTTP
  themselves.
- A time after which an idle server is stopped.

## Capabilities

### New Capabilities

- `local-connectors`: the servers Duq runs itself.

### Modified Capabilities

- `external-connectors`: the requirement "Connections are kept in Postgres".

## Impact

- `Dockerfile` (the final stage), `.github/workflows/environment.yaml` (the mirrors of the Node.js and uv images),
  `deploy/compose.yaml` (the volume), `deploy/.env.example`, `test/compose`.
- `internal/connectors` (`Manager`, `Provider`, the store), `internal/connectors/mcp`,
  `internal/connectors/registry`, `internal/connectors/postgres`, `internal/connectors/connectorstest`,
  `internal/migrations`, `cmd/duq`.
- `docs/architecture.md`, `AGENTS.md`, `README.md`.
- New dependencies: the images of Node.js and of uv, copied into the project's mirror and pinned by digest. No new
  Go module: `mcp.CommandTransport` is in the SDK the core already has.
