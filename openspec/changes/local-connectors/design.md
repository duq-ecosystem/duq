## Context

`connector-sign-in` left the core with a client of MCP servers by address (`internal/connectors/mcp`), a manager
that keeps each server's tools in Postgres, and secrets sealed in Postgres. The registry client
(`internal/connectors/registry`) returns only servers with a remote address.

ToolHive v0.81.0 was run for this design in a container beside another container. `thv serve` is a REST API
(`docs/server/swagger.json`, prefix `/api/v1beta`). `POST /workloads` with an `image` of the form `npx://<pkg>@<ver>`,
`uvx://<pkg>@<ver>` or an OCI reference builds an image when needed, starts the server in a container with every
capability dropped, and proxies its stdio as streamable HTTP on a port of the `thv` container; with
`"host":"0.0.0.0"` that port answers other containers of the network. `tools/list` and `tools/call` through it were
verified. After a restart of the `thv` container a workload's container lives and its proxy does not, until
`POST /workloads/{name}/restart`, which brings it back on the same port.

## Goals / Non-Goals

**Goals:** a package server is connected by the same words, card and tools as a server with an address; the code
of Duq's own is a REST client and a mapping of the registry's packages.

**Non-Goals:** see the proposal.

## Decisions

### D-1. The service `runner`

`deploy/compose.yaml` gains the service `runner`: the image `ghcr.io/duq-ecosystem/mirror/toolhive:v0.81.0@sha256:…`,
user `0:0`, the command `serve --host 0.0.0.0 --port 8080 --allowed-origins=http://runner:8080`, the volume
`/var/run/docker.sock`, the named volume `runner-data` as its `HOME`, the health check `GET /health` of its API, and
the network `runner`, which only it and the service `duq` join. It publishes no port. The service is in every
installation, without a profile. `disable_usage_metrics` is set in its configuration.

The API has no authentication, and the socket makes it root on the machine; the network `runner` is what bounds who
reaches it, as the network of `engine` does.

### D-2. The client

`internal/connectors/runner` is an HTTP client of `DUQ_RUNNER_URL` (`http://runner:8080`):

- `Create(ctx, Workload) (port int, err)` — `POST /api/v1beta/workloads` with `name`, `image`, `cmd_arguments`,
  `env_vars`, `transport: "stdio"`, `proxy_mode: "streamable-http"`, `host: "0.0.0.0"`, `network_isolation: false`;
- `Status(ctx, name) (string, error)` — `GET /api/v1beta/workloads/{name}/status`;
- `Restart(ctx, name) error` — `POST /api/v1beta/workloads/{name}/restart`;
- `Delete(ctx, name) error` — `DELETE /api/v1beta/workloads/{name}`.

`connectors` declares the port `Runner` with these four; the unit tests give the manager a `Runner` of the package
`connectorstest`, which is in-memory state of this repository's port, not an imitation of ToolHive. The client
itself is tested with a `http.RoundTripper` of the test and verified against the real ToolHive in `test/compose`.

### D-3. The package of a registry entry

`registry` returns, for an entry without a remote, the first of its packages in the order `oci`, `pypi`, `npm`
whose transport is `stdio` and whose every required argument has a constant value; an entry without such a package
is not returned. The workload's `image` is `npx://<identifier>@<version>` for npm, `uvx://<identifier>@<version>`
for PyPI, `<identifier>:<version>` for an image; its `cmd_arguments` are the package's arguments with values, in
their order. The publisher's `runtimeArguments` are not read.

### D-4. Connecting

`Manager.finish` of a connector with a package: every required variable without a declared value is asked from the
owner (the question of `key-by-reply`), one after another, and kept in the secret `connector/<name>`. Then
`Runner.Create` with the name `duq-<connector>`, the declared and the asked variables. The manager then waits for
`Status` to be `running`, asking once a second within `DUQ_CONNECTORS_START_TIMEOUT` (default 300; an image is
built on the first run); this is the polling of an external API's readiness. The connector's `url` becomes
`http://runner:<port>/mcp`, its transport `streamable-http`, and the connection goes on as any other: the tools are
read and kept.

A runner that does not answer is told as `<title> runs on the server, and the runner does not answer.`.

### D-5. A session with a package server

Before the `mcp` session of a connector with a package, the provider asks `Status`; when it is not `running` it
calls `Restart` and waits as in D-4. A status that says the workload does not exist calls `Create` again from the
connector's package and the secret. This is how a restart of the runner, of the machine or a lost volume is
survived, from Postgres alone.

### D-6. Removing

`Manager.Remove` of a connector with a package calls `Runner.Delete`, then removes the connector and its secret.

### D-7. What the owner reads

A search line of a package server ends with `(runs on the server: <type> <identifier> <version>)`; `/connectors`
shows the same after the connector's title.

### D-8. Tests

Unit: the choice of a package, the workload of each type, the variables, the wait, the restart and the re-creation,
with `connectorstest`. `test/compose`: the stack's `runner` is healthy; a workload of a small npm server is created
through the client, its tools are listed, the runner is restarted, the tools are listed again, the workload is
deleted. Production: the scenarios without `Pipeline:`.

## Risks / Trade-offs

- ToolHive's run configuration keeps the variables' values unsealed on `runner-data` → the volume is root's on the
  machine, as the container's own environment in Docker is; named in the proposal.
- The API is `v1beta` and ToolHive releases often → the image is pinned by digest; `test/compose` runs the whole
  path against it, so an update that breaks it fails the pipeline.
- ToolHive pulls the base images of its npm and PyPI builds by tag → they are ToolHive's choice, as the packages
  themselves are the publisher's.
- Built images are never removed → named in the proposal.

## Migration Plan

`000N_connector_packages.sql` adds `package json` and `env json NOT NULL DEFAULT '[]'` to `connectors`. The
deployment starts the new service with the stack.
