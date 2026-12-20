## Context

`internal/connectors/mcp` opens one session per call to a server by its address, on
`github.com/modelcontextprotocol/go-sdk`. The same SDK has `mcp.CommandTransport{Command *exec.Cmd}`, which starts a
process and speaks MCP over its standard streams. The registry client returns only servers with a remote address.
The image's final stage is `distroless/base-debian12:nonroot`, which has no shell and no Node.js.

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

The final stage of `Dockerfile` becomes the mirror of `node:<version>-bookworm-slim`, pinned by digest, with `uv`
and `uvx` copied from the mirror of `ghcr.io/astral-sh/uv`, pinned by digest. It keeps the user 65532 of the
present image, so the volumes of an installation stay its own. Debian's C library serves the engine runtime as
before.

### D-2. The package of a registry entry

`registry` returns, for an entry without a remote, the first of its packages in the order `pypi`, `npm` whose
transport is `stdio` and whose every required argument has a constant value; an entry without such a package is
not returned. The command is `npx --yes <identifier>@<version> <arguments>` for npm and
`uvx --from <identifier>==<version> <identifier> <arguments>` for PyPI, the arguments being the package's with
values, in their order. The publisher's `runtimeArguments` are not read.

### D-3. What is kept

`Connector` gains `Package{Type, Identifier, Version string; Arguments []string}` and `Env []string`; a connector
with a package has the transport `stdio` and no address. Migration `000N_connector_packages.sql`: `package json`,
`env json NOT NULL DEFAULT '[]'`.

### D-4. The process

`mcp.Client` keeps one session per connector with a package, opened at the first call over `CommandTransport` and
used by the calls that follow; a call that finds the session ended opens a new one. Opening is bounded by
`DUQ_CONNECTORS_START_TIMEOUT` (default 300: the first start downloads the package). The sessions are closed when
the core stops, which ends the processes.

The process's environment is exactly: `PATH` and `HOME` of the core, `npm_config_cache` and `UV_CACHE_DIR` under
`DUQ_CONNECTORS_DIR` (default `/var/lib/duq/connectors`, the volume `connectors`), the package's variables with
declared values, and the owner's values of the secret `connector/<name>`. Its working directory is
`DUQ_CONNECTORS_DIR`. Nothing else of the core's environment reaches it.

A server whose process does not start, or ends before it answers, is told as
`<title> did not start: <the last line of its error output>`.

### D-5. Connecting and the variables

`Manager.finish` of a connector with a package: every required variable without a declared value is asked from the
owner as a server's key is (`client-interface`), one after another, and kept in the secret. Then the tools are read through
the session and kept, as for any server.

### D-6. Removing

`Manager.Remove` closes the connector's session, then removes the connector and its secret.

### D-7. What the owner reads

A search line of a package server ends with `(runs beside Duq: <type> <identifier> <version>)`; `/connectors` shows
the same after the connector's title.

The card of `connectors_connect` for a package server, by `tools.Tool.Card` of `connector-hardening`, is
`Connect <title> — runs beside Duq: <type> <identifier> <version>`, then `Asks for: <variables>` when the package
declares required variables, then `Not checked by Duq.` for a server that is not shipped with Duq; the approval
runs exactly the package the card named. The search line carries the mark `(not checked by Duq)` after its other
marks. This change is implemented after `connector-hardening`.

### D-8. Tests

Unit: the choice of a package, the command of each type, the environment, the variables and their questions, one
session for many calls and a new one after its end — with a transport of the test in place of `CommandTransport`
(`mcp.NewInMemoryTransports` of the SDK), so no process is started. `test/compose`: the image has `node`, `npx`,
`uv` and `uvx`; the core of the stack connects a small npm server and a small PyPI server and lists their tools.
Production: the scenarios without `Pipeline:`.

## Risks / Trade-offs

- A package's code runs in the core's container, as the core's user → it is given none of the core's variables,
  and the owner approves every connection by its card; this is the protection every assistant read here has.
- The image grows by Node.js and uv → the price of running what the registry publishes.
- An `oci` package cannot be run → named in the proposal; they are one in twenty of the registry's packages.

## Migration Plan

The migration adds the two columns. The deployment replaces the image; the new volume is created empty.
