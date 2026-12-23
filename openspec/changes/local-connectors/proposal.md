## Why

Duq connects only MCP servers that have an address. In the official MCP Registry 1750 of 39446 active servers have
none (counted on 23.12.2026): they are published as a package and speak over their standard input and output, so
somebody has to run them. 1485 of these are npm or PyPI packages. Until Duq runs them, "connect any MCP server" is
not done; this is the fourth and last part of the MCP connectors.

A package is somebody else's program. Run in the core's container it could read the core's environment through
`/proc`: the key of the store of secrets and the password of the database, as checked on production on 23.12.2026
with a process of the same user. Duq has met this with a vendor's runtime already and runs it in the service
`engine`, which holds nothing of Duq (`engine-isolation`). A package runs the same way.

## What Changes

- The stack gains the service `packages`: `duq packages`, the image of the core on a network of its own with the core.
  It runs a package as a child process and carries its input and output over gRPC. It is given no key, address or
  password of Duq.
- The image carries Node.js with `npx` and uv with `uvx`.
- `connectors_search` offers the registry's servers without an address that are published as a `pypi` or `npm`
  package, and names the package; the card names exactly what will run.
- Connecting, asking for a key (`/key`), the list, the states of the tools, approval and removal are those of any
  server.

## What is stored

- `connectors` gains `package` (json: the type, identifier, version and arguments; null for a server with an address),
  which is what is run again after a restart. The variables the package declares are kept in `headers`, whose form
  they have: a name, a description, a value, whether it is required.
- The values the owner gives: the secret `connector/<identity>`, as for any server.
- The volume `packages` of the stack: what npm and uv downloaded, and what a package writes into its home. A restart
  downloads nothing again.
- One variable in `deploy/.env.example`, `DUQ_PACKAGES_START_TIMEOUT`. The addresses and the directory are constants
  of `deploy/compose.yaml`, as those of the service `engine` are.

## What is deliberately absent

- The node, Docker, a container per server, ToolHive, Docker's MCP Gateway.
- Packages of the types `oci`, `mcpb`, `nuget` and `cargo`, and packages that speak HTTP themselves.
- The publisher's arguments of `npx` and `uvx` (`runtimeArguments`).
- A question for a variable the publisher did not mark required, as for a header.
- A time after which an idle server is stopped.
- An upgrade of a kept package: the connector is removed and connected again.

## Capabilities

### New Capabilities

- `local-connectors`: the servers Duq runs itself.

### Modified Capabilities

- `external-connectors`: the search, the failure of a connection, the list, the port of the registry, what is stored,
  the libraries.
- `connector-hardening`: the cards of a connection, of a tool and of a removal.
- `foundation`: the services of the stack, the commands of `duq`, the test of the stack.
- `engine-claude`, `architecture`: the start of a program is shared by the runtimes and the packages.

## Impact

- `Dockerfile`, `deploy/compose.yaml`, `deploy/.env.example`, `test/compose`, `test/integration`.
- `proto/duq/packages/v1`, `internal/gen`.
- `internal/child` and `internal/connectors/packages` (new), `internal/engine/process`, `internal/connectors` and its
  `manager`, `mcp`, `registry`, `postgres`, `connectorstest`, `internal/migrations`, `cmd/duq`.
- `docs/architecture.md`, `docs/capabilities.md`, `AGENTS.md`, `README.md`, `.golangci.yaml`.
- New dependencies: the images of Node.js and of uv, copied into the project's mirror and pinned by digest. No new Go
  module.
