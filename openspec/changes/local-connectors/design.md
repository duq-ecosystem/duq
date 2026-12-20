## Context

`connectors.Manager` connects a server by its address: `mcp.Client` opens one session per call over streamable
HTTP or SSE. The registry client keeps only entries with a remote address. The core reaches the host through the
node (`P-4`), a host service that opens a gRPC stream to the core (`LinkService.Connect`) and today answers two
requests: its information and the switch of the engine. The server's node is named by `DUQ_NODE_NAME`.

What the programs that run package servers do, read in their source:

- **Docker MCP Gateway** runs `docker run --rm -i --init --security-opt no-new-privileges --cpus 1 --memory 2Gb
  --pull never -l … -e NAME … image command` and gives it to the MCP SDK's `CommandTransport`. An npm package runs in
  a `node` image as `npx --yes <id>@<version>`, a PyPI package in a `uv` image as `uvx --from <id>==<version> <id>`,
  each with a named cache volume per server. A registry server is long-lived: started at the first call, kept until
  the Gateway stops, never restored — it is started again. A secret is passed as `-e NAME` with the value in the
  environment of the `docker` process, never in the arguments. Of the publisher's `runtimeArguments` it takes the
  user and the volumes and drops the rest. It chooses among a server's packages in the order oci, pypi, npm.
- **ToolHive** creates the container with every capability dropped and keeps it running.
- **LibreChat** and **Open WebUI** run a stdio server as a child process of the application and allow it to an
  administrator only, because it is arbitrary code.
- **OpenClaw** labels the containers it starts and removes the ones a dead process left.

## Goals / Non-Goals

**Goals:** a package server of the registry is connected from the chat with no step on the server; its code runs
in a container that has no route to the stack; nothing but Postgres is needed to run it again.

**Non-Goals:** see "What is deliberately absent" of the proposal.

## Decisions

### D-1. A program on a node

The port `nodes` gains:

- `Run(ctx, name, requestID string, p Program) (io.ReadWriteCloser, error)` — the node `name` starts the program;
  what is written reaches its standard input, what is read is its standard output, `Close` stops it. A read after
  the program ended returns `io.EOF`, or a `RemoteError` with the node's cause when it failed.
- `Forget(ctx, name, requestID, connector string) error` — the node removes the container and the cache of the
  connector.

`Program` is `{Connector string, Image string, Command []string, Env map[string]string}`.

`proto/duq/node/v1/link.proto` gains, to the node: `ProgramStart{request_id, connector, image, command, env}`,
`ProgramInput{request_id, data}`, `ProgramStop{request_id}`, `ProgramForget{request_id, connector}`; from the node:
`ProgramOutput{request_id, data}`, `ProgramEnd{request_id, error}`, `ProgramForgetResult{request_id, error}`.
`ProgramEnd` is the last frame of a program. The end of the stream ends every program of that node on both sides.

### D-2. The container

`cmd/duq-node` runs, for a `ProgramStart`:

```
docker run --rm -i --init --security-opt no-new-privileges --cap-drop ALL
  --cpus <DUQ_CONNECTORS_CPUS> --memory <DUQ_CONNECTORS_MEMORY> --pids-limit <DUQ_CONNECTORS_PIDS>
  --label duq.connector=<connector> --volume duq-connector-<connector>:/cache
  --env npm_config_cache=/cache --env UV_CACHE_DIR=/cache --env <NAME> … <image> <command…>
```

The values of the program's variables are in the environment of the `docker` process and not in its arguments.
The container is on Docker's default network: it reaches the internet and has no route to the stack, whose ports
are published on `127.0.0.1` only. The node writes `ProgramInput` to the process's standard input, sends its
standard output as `ProgramOutput`, writes its standard error to the node's log, and sends `ProgramEnd` when it
exits, with the exit status as the error when it is not zero. `ProgramStop` and the end of the stream close the
standard input and stop the container (`docker stop` by the label and the request).

`connector` is checked against the connector name pattern, and the image and the command are passed as separate
arguments, so nothing of a request is read as a flag: the node runs this one command and no other.

For `ProgramForget` the node runs `docker rm --force` of the containers with the label and `docker volume rm` of
the volume. At its start the node removes every container with a label `duq.connector`: a node that stopped left
none of its own.

The three bounds are read by the node from its environment file, as its other variables are; `.env.example` has
`DUQ_CONNECTORS_CPUS=1`, `DUQ_CONNECTORS_MEMORY=2g`, `DUQ_CONNECTORS_PIDS=256`.

### D-3. What is run

The registry client keeps, for an entry without a remote address, its first package, in the order `oci`, `pypi`,
`npm`, whose transport is `stdio` and whose every required argument has a constant value. `Entry` gains
`Package{Type, Identifier, Version string, Arguments []string}` and `Env []Variable`; `Variable` is
`{Name, Description, Value string, Required, Secret bool}`, `Value` being the declared value or default. An entry
with a remote address is connected by its address, as today.

The program of a connector:

| Type | Image | Command |
|---|---|---|
| `npm` | `DUQ_CONNECTORS_NODE_IMAGE` | `npx --yes <identifier>@<version> <arguments…>` |
| `pypi` | `DUQ_CONNECTORS_UV_IMAGE` | `uvx --from <identifier>==<version> <identifier> <arguments…>` |
| `oci` | `<identifier>`, with `:<version>` when it names no tag or digest | `<arguments…>` |

The two images are copies in the project's registry named with their digests, added to `.env.example` and to the
list `.github/workflows/environment.yaml` copies. Arguments are the package's `packageArguments` in their order: a
positional one is its value, a named one is its name and its value. `runtimeArguments` are not read.

### D-4. The values of the variables

A required variable without a value waits for the owner's value exactly as a required header without one does:
the connection answers `<title> needs a key: <description> The owner sends: /key <name> <key>`, `/key` keeps the
value in the secret `connector/<name>` under the variable's name and goes on. A variable with a value is passed
with it; one that is neither required nor given a value is not passed. `Connector` gains `Package` and `Env`; its
`Transport` is `stdio` and its `URL` is empty.

### D-5. The session

`mcp.Server` gains `Program *Program` and `Open func(ctx) (io.ReadWriteCloser, error)`, which `Manager.server`
binds to `nodes.Run` of the node `DUQ_NODE_NAME`. For such a server `mcp.Client` keeps one session per connector
over the SDK's `IOTransport`: opened at the first `Tools` or `Call`, within `DUQ_CONNECTORS_START_TIMEOUT` (300 in
`.env.example`: the image and the package are downloaded then), reused by the calls that follow, each bounded by
`DUQ_CONNECTORS_TIMEOUT`. A session whose program ended is dropped, and the next call opens a new one. The core
that stops closes every session. Nothing of a session is kept across a restart.

A node that is not connected gives the text `<title> runs on the server, and the server's node is not connected.`;
a program that does not start, or ends, gives `<title> did not answer: <cause>`, as a server with an address does.

`Manager.Remove` asks `nodes.Forget` after it closes the session.

### D-6. The search and the list

A line of `connectors_search` for a package ends with `(runs on the server: <type> <identifier> <version>)`, before
`(needs a key)`. A line of `/connectors` shows `<type> <identifier> <version>` where a server with an address shows
its address.

### D-7. Tests

Unit tests: the frames over a `bufconn` pair of the link and the node's handling with the command replaced by a
function of the test; the arguments of `docker run` as a pure function; `nodestest` gains `Run` over an in-memory
pipe to a function of the test, and `Forget`; the manager and the kept session against it with an MCP server of the
SDK on the other end of the pipe; the registry client by a `RoundTripper`. Integration, in `test/integration`: the
node runs a container of the `node` image that repeats its input, with the real Docker; the contract suite of the
store with the new columns.

## Risks / Trade-offs

- A package is code of a stranger. It runs with no capability, bounded, without the stack's network and without a
  host file; it does reach the internet, and it receives the values the owner gave it. The owner confirms the
  connection on a card, and the search names the package.
- A value of the owner passes the node on its way to the container. The node keeps nothing; on the server the link
  is on `127.0.0.1`.
- The first call waits for a download → `DUQ_CONNECTORS_START_TIMEOUT`, and the cache volume for the next start.
- A container that ignores the end of its input → it is stopped by its label, and removed at the node's next start.
- The node must be of the version that knows the new frames → the installer copies the node from the image at every
  deployment, as it does today.

## Migration Plan

`0003_connector_packages.sql` adds `package json` and `env json NOT NULL DEFAULT '[]'` to `connectors`. `duq
deploy` gives the new variables from `.env.example` and replaces the node. Kept connectors are untouched.
