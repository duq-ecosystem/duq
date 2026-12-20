## Why

Duq connects only an MCP server that already runs somewhere and has an address. Most servers of the official MCP
Registry are not such: of the entries with a package, three in four are an npm package and one in seven a PyPI
package, almost all speaking stdio, and the program that connects them has to start them. The owner asked that any
MCP server connects; a server published as a package is part of that, and today Duq cannot connect it.

The design follows the two programs that run package servers for a host on a server, read in their source: the
Docker MCP Gateway and ToolHive. Both start each server in a container of its own.

## What Changes

- A server of the registry published as an npm package, a PyPI package or a container image, speaking stdio, is
  found by `connectors_search` and connected by `connectors_connect` like any other.
- Duq runs it on the server, in a container of its own, through the server's node: the node starts the container
  and passes the server's input and output over its link to the core (`A-24`: everything that acts on a machine is
  a node).
- The container is started when the server's tools are first needed and kept while the core runs; after a restart
  of the core it is started again from what Postgres keeps.
- The values a package declares as environment variables are asked from the owner by `/key`, as a server's key is,
  and kept in the store of secrets.
- Removing the connector removes its container and its cache.
- New variables: `DUQ_CONNECTORS_NODE_IMAGE` and `DUQ_CONNECTORS_UV_IMAGE` (the images npm and PyPI packages run
  in, by digest), `DUQ_CONNECTORS_START_TIMEOUT`, and the node's bounds of a container `DUQ_CONNECTORS_CPUS`,
  `DUQ_CONNECTORS_MEMORY`, `DUQ_CONNECTORS_PIDS`.

## What is stored

- The table `connectors` gains two columns: `package`, what to run (the registry type, the identifier, the version
  and the arguments), null for a server with an address; and `env`, the environment variables the package declares.
  They are there because the container is started again after every restart of the core from these facts alone.
- The secret `connector/<name>` holds the values the owner gave for the variables, beside the values of headers it
  holds today.
- On the server, outside Postgres: the container, which is not state (it is started again), and the Docker volume
  `duq-connector-<name>`, the package manager's cache of that server, which only saves a download.

## What is deliberately absent

- The Docker socket in the core. The core asks the node; the node runs on the host already and starts the stack.
- A server on a node other than the server's, such as the owner's laptop.
- The package types `mcpb`, `nuget` and `cargo`, a package that speaks HTTP, and a package with a required argument
  that has no constant value. Neither the Gateway nor ToolHive runs `mcpb`. Such a server is not offered.
- The publisher's `runtimeArguments`: they are flags of `docker run` (a mount of a host file among them) and are
  not obeyed. The Gateway takes two of them; Duq takes none.
- A mount of a file or directory of the host, a network policy for the container, and a timer that stops an idle
  container. The Gateway has no such timer.
- A connection of a package by anything but its name in the registry.
- The digest of a publisher's image: the image is run by the reference the registry gives.

## Capabilities

### New Capabilities

- `local-connectors`: a server published as a package runs on the server in a container and is connected like any
  other.

### Modified Capabilities

- `external-connectors`: the requirement "Connections are kept in Postgres" — the two new columns.

## Impact

- `proto/duq/node/v1`, `internal/gen`: the frames of a program on the link.
- `internal/nodes`, `internal/nodes/link`, `internal/nodes/nodestest`: `Run` and `Forget`.
- `cmd/duq-node`: the container of a program, its bounds, the removal of what a stopped node left.
- `internal/connectors`, `internal/connectors/registry`, `internal/connectors/mcp`, `internal/connectors/postgres`,
  `internal/connectors/connectorstest`: packages, variables, the kept session of a stdio server.
- `internal/migrations/0003_connector_packages.sql`.
- `cmd/duq`, `deploy/.env.example`, `deploy/compose.yaml`, `.github/workflows/environment.yaml` (the copies of the
  two images), `test/integration`, `test/compose`.
- `docs/architecture.md`, `AGENTS.md`, `README.md`.
- No new dependency and no new process of the stack.
