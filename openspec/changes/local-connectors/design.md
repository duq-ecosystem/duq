## Context

`internal/connectors/mcp` opens one session per call to a server by its address, on
`github.com/modelcontextprotocol/go-sdk`. The same SDK has `mcp.CommandTransport{Command *exec.Cmd}`, which starts a
process and speaks MCP over its standard streams. The registry's client returns the remotes of an entry only, and the
manager connects only a server with a remote. The image's final stage is `distroless/base-debian12:nonroot`, which
has no shell and no Node.js.

Read for this design, in their sources: Hermes (`tools/mcp/connection.py`, Node and uv in its `Dockerfile`),
LibreChat (`packages/api/src/mcp/connection.ts`, uv copied into its Node image "for extended MCP support"),
OpenClaw, Codex, OpenCode. All start a child process with the SDK's stdio transport; the protection they share is
that the child is given a short list of variables instead of the assistant's environment.

## Goals / Non-Goals

**Goals:** a package server is connected by the same words, card and tools as a server with an address, with the
SDK's own transport and no program between.

**Non-Goals:** see the proposal.

## Decisions

### D-1. The image

The final stage of `Dockerfile` becomes `node:<version>-bookworm-slim`, named as the project's mirror copy
`ghcr.io/duq-ecosystem/mirror/node:<version>-bookworm-slim@sha256:…`, with `uv` and `uvx` copied from
`ghcr.io/duq-ecosystem/mirror/astral/uv:<version>@sha256:…`, the copy of Docker Hub's `astral/uv`.
`.github/workflows/environment.yaml` copies both into the mirror as it copies every Docker Hub image the repository
names; it is not changed. The stage keeps the user 65532 of the present image, so the volumes of an installation
stay its own. Debian's C library serves the engine runtime as before.

### D-2. The package of a registry entry

`registry` returns every package of an entry with its type, identifier, version, transport, arguments and
variables, as it returns every remote. The manager chooses, for an entry without a remote, the first of its
packages in the order `pypi`, `npm` whose transport is `stdio` and whose every required argument has a constant
value; an entry without a remote or such a package gets no search line and is refused at a connection. The command
is `npx --yes <identifier>@<version> <arguments>` for npm and `uvx --from <identifier>==<version> <identifier>
<arguments>` for PyPI, the arguments being the package's with values, in their order. The publisher's
`runtimeArguments` are not read.

### D-3. What is kept

`connectors.Connector` gains `Package{Type, Identifier, Version string; Arguments []string}` and `Env []string`; a
connector with a package has the transport `stdio` (a new constant beside `StreamableHTTP` and `SSE`) and no
address. `connectors.Server` gains the same package and the variables' values, which the manager fills from the
secret. Migration `<next free number>_connector_packages.sql`: `package json`, `env json NOT NULL DEFAULT '[]'`.

### D-4. The process

`mcp.Client` keeps one session per connector with a package, opened at the first call over `CommandTransport` and
used by the calls that follow; a call that finds the session ended opens a new one. Opening is bounded by
`DUQ_CONNECTORS_START_TIMEOUT` (`300` in `deploy/.env.example`: the first start downloads the package; no default in
code). The sessions are closed when the core stops, which ends the processes. `CommandTransport.MaxLineLength` is
`DUQ_CONNECTORS_BODY_LIMIT`, so the bound of `What a server sends is bounded` holds for a package server.

The process's environment is exactly: `PATH` and `HOME` of the core, `npm_config_cache` and `UV_CACHE_DIR` under
`DUQ_CONNECTORS_DIR` (`/var/lib/duq/connectors` in `deploy/.env.example`, the volume `connectors`; no default in
code), the package's variables with declared values, and the owner's values of the secret `connector/<name>`. Its
working directory is `DUQ_CONNECTORS_DIR`. Nothing else of the core's environment reaches it.

A server whose process does not start, or ends before it answers, is told as
`<title> did not start: <the last line of its error output>`.

### D-5. Connecting and the variables

`finish` of `internal/connectors/manager` for a connector with a package: every required variable without a
declared value is asked from the owner as a server's key is (`Manager.Key`, the command `/key` today; the client
once `client-interface` moves the key there), one after another, and kept in the secret. Then the tools are read
through the session and kept, as for any server.

### D-6. Removing

`Manager.Remove` closes the connector's session, then removes the connector and its secret.

### D-7. What the owner reads

A search line of a package server ends with `(runs beside Duq: <type> <identifier> <version>)`; `connectors_list`
and `/connectors` show the same in place of the address.

The card of `connectors_connect` for a package server, made by `connectCard` of the manager's provider, is `Connect <title> — runs beside Duq: <type> <identifier> <version>`, then `Asks for: <variables>`
when the package declares required variables, then `Not checked by Duq.`; the approval runs exactly the package the
card named. The search line carries the mark `(not checked by Duq)` after its other marks. The mark is the owner's
decision of 20.12 for every server not shipped with Duq; `connector-hardening` as archived does not carry it, so
this change gives it to package servers only, which are never shipped. The card of a package server's tool
(`serverCard`) names the package's identifier where the card of a server with an address names its host.

### D-8. Tests

Unit: the choice of a package, the command of each type, the environment, the variables and their questions, one
session for many calls and a new one after its end — with a transport of the test in place of `CommandTransport`
(`mcp.NewInMemoryTransports` of the SDK), so no process is started. `test/compose`: the image has `node`, `npx`,
`uv` and `uvx`; the core of the stack connects a small npm server and a small PyPI server and lists their tools.
Production: the scenarios without `Pipeline:`.

## Structure

| Package | What changes | Decisions |
|---|---|---|
| `internal/connectors` | `Connector` and `Server` gain the package and the variables; `Entry` gains its packages; the constant `Stdio` | D-2, D-3 |
| `internal/connectors/manager` | The choice of a package, the variables and their questions, the search line, the card, the list, removing | D-2, D-5 … D-7 |
| `internal/connectors/mcp` | The kept session of a package server over `CommandTransport`, its environment, its start and its end | D-4 |
| `internal/connectors/registry` | Every package of an entry | D-2 |
| `internal/connectors/postgres` | The two columns | D-3 |
| `internal/connectors/connectorstest` | The contract of the store keeps a package and its variables; the registry in memory holds packages | D-3 |
| `internal/migrations` | One migration, the next free number | D-3 |
| `cmd/duq` | Reads the two variables (`environment.AbsolutePath`, `environment.Seconds`) and gives them to the client | D-4 |

Dependencies stay as `external-connectors` states them: `manager`, `mcp`, `registry`, `postgres` and
`connectorstest` import `internal/connectors` and not each other; `mcp` adds `os/exec` of the standard library,
which no rule of `.golangci.yaml` forbids to an adapter. No port gains a method.

Libraries: `github.com/modelcontextprotocol/go-sdk` v1.9.1, already in `go.mod`; `mcp/cmd.go`,
`CommandTransport{Command, TerminateDuration, MaxLineLength}`, `Connect` starts the command and speaks over its
standard streams, `Close` closes its input and ends it; `mcp/transport.go`, `NewInMemoryTransports` for the unit
tests. Read in the module cache.

## Risks / Trade-offs

- A package's code runs in the core's container, as the core's user → it is given none of the core's variables,
  and the owner approves every connection by its card; this is the protection every assistant read here has.
- A package's process opens its own connections, past the dialer of the core that `connector-hardening` refuses a
  private address with → it reaches what the core's container reaches on its networks (Postgres among them, without
  its password, which the process is not given).
- The image grows by Node.js and uv → the price of running what the registry publishes.
- An `oci` package cannot be run → named in the proposal; they are one in twenty of the registry's packages.

## Migration Plan

The migration adds the two columns. The deployment replaces the image; the new volume is created empty.
