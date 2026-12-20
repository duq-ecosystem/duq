## Why

Duq connects only MCP servers that have an address. About one server of ten in the official MCP Registry has none:
it is published as an npm or PyPI package or a container image and speaks over its standard input and output, so it
has to be run beside Duq. Until Duq runs them, "connect any MCP server" is not done; this is the fourth part of the
MCP connectors.

A maintained program that does exactly this exists: ToolHive (Apache-2.0) runs an MCP server of a package in a
container of its own and gives it an HTTP address. Duq ships it as a service of its stack instead of writing a
runner of containers. Docker's MCP Gateway was the other candidate; its repository is archived.

## What Changes

- The stack gains the service `runner`, ToolHive's API server, with the machine's Docker socket, on a network it
  shares with the core only.
- `connectors_search` offers the registry's servers published as an `oci`, `pypi` or `npm` package that speaks
  stdio, and names the package.
- Connecting such a server asks the runner for a workload of the package and then connects to the workload's
  address as to any server with an address: the same client, the same kept tools, the same states.
- A required variable of the package without a value is asked from the owner by Duq's question (`key-by-reply`).
- Before a session with such a server the core asks the runner for the workload's status and has it restarted when
  it does not run.
- Removing the connector deletes the workload.

## What is stored

- `connectors` gains `package` (json: the type, the identifier and the version of the package, null for a server
  with an address) — to tell the owner what runs and to ask the runner for it again — and `env` (json array of the
  names of the variables asked from the owner). The connector's `url` holds the workload's address.
- The values of the variables: the secret `connector/<name>`, as a server's headers are.
- ToolHive keeps its own state on the volume `runner-data`: the workloads and their run configurations, which hold
  the variables' values unsealed. It is the runner's working copy; Postgres stays the source the core restores from.

## What is deliberately absent

- A runner of containers of Duq's own, and any part of the node in this: the node is asked nothing.
- The Docker socket in the core.
- ToolHive's network isolation of a workload (its outbound allow-list): it starts two helper images that ToolHive
  pins by no digest. A workload has the network of an ordinary container.
- Packages of the types `mcpb`, `nuget`, `cargo`; packages that speak HTTP themselves; files of the host given to a
  server.
- The removal of the images ToolHive builds for npm and PyPI packages: ToolHive has no call for it. They stay in
  the machine's Docker until its owner prunes them.

## Capabilities

### New Capabilities

- `local-connectors`: the servers Duq runs on its machine.

### Modified Capabilities

- `external-connectors`: the requirement "Connections are kept in Postgres".

## Impact

- `deploy/compose.yaml` (the service `runner`, its network and volume), `deploy/.env.example`,
  `.github/workflows/environment.yaml` (the mirror of ToolHive's image), `test/compose`.
- New package `internal/connectors/runner`: the HTTP client of ToolHive's API.
- `internal/connectors` (`Manager`, `Provider`, the store), `internal/connectors/registry`,
  `internal/connectors/postgres`, `internal/connectors/connectorstest`, `internal/migrations`, `cmd/duq`.
- `docs/architecture.md`: the runner as a process of the stack; `A-24` gains the sentence that a vendor's program
  shipped in the stack may act on the machine's Docker on the core's request. `AGENTS.md`, `README.md`.
- New dependency: the image `ghcr.io/stacklok/toolhive`, copied into the project's mirror and pinned by digest.
