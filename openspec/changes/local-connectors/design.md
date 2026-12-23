## Context

A connected server is reached by `internal/connectors/mcp` in a session of the MCP Go SDK, which the manager holds, one
a server, and opens again when it ended (`Manager.session`). The service `engine` is the precedent of running somebody
else's program: the image of the core, a network with the core alone, gRPC, no key of Duq.

Measured for this design: `@modelcontextprotocol/server-everything` by `npx` and `mcp-server-time` by `uvx` answer
`initialize` in an image of `node:26.15.1-bookworm-slim` with uv 0.14.0, as the user 65532 with no capability; uv
fetches a Python by itself. The image is 293 MB unpacked.

## Goals / Non-Goals

**Goals:** a package server is connected by the same words, card and tools as a server with an address; its program
reaches nothing of Duq.

**Non-Goals:** see the proposal.

## Decisions

### D-1. The image

The final stage of `Dockerfile` becomes `node:26.15.1-bookworm-slim`, with `uv` and `uvx` of `astral/uv:0.14.0`, both
named as copies in the project's mirror and pinned by digest; the job `mirror` of `ci.yaml` copies them. One image
serves every service, as before: a second one would be a second name to publish, deploy and keep in step. The stage
makes the user 65532 of the present image, so that the volumes of an installation stay its own, and takes the
certificates of the authorities from the stage `build`, as the slim image has none.

### D-2. The service

`duq packages` serves `duq.packages.v1.PackageService` and gRPC's health service at `DUQ_PACKAGES_GRPC_ADDR`;
`duq packages healthcheck` asks the latter. In `deploy/compose.yaml` the service `packages` is on the network
`packages` with the core alone and has the volume `packages`. `init: true` collects the processes a killed package
leaves behind. The core waits for its health at the start of the stack, as it does for `engine`.

The one method `Run` is a stream both ways. The first request is the package with its variables; every later one is a
piece of the program's input. Every response is a piece of its output, and the last one is its end, with the last 2000
characters of its error output: `npx` and `uvx` say why they failed over several lines. The end of the stream kills the
program.

### D-3. The program

`internal/child` holds the start of a program in a process group of its own, which is killed whole when the program is
killed or exits. It is moved out of `internal/engine/process`, which keeps the runtime of an engine on top of it. The
service makes the command from the type of the package: the core cannot ask it for another program. `HOME` is
`DUQ_PACKAGES_DIR`, so npm, uv and the package keep their files in the volume.

### D-4. The session

`connectors.Packages` is a port of one method, `Run`, which returns the input and output of a running package. The
client of the servers opens a session over it by the SDK's `IOTransport`. A line, one message, of more than
`DUQ_CONNECTORS_BODY_LIMIT` bytes ends the reading with the error of a response that is too large: the SDK's own
`MaxLineLength` ends it with an error nothing can tell apart. Opening is bounded by `DUQ_PACKAGES_START_TIMEOUT` (120 in `deploy/.env.example`: the
first start downloads the package), each request by `DUQ_CONNECTORS_TIMEOUT`. A request that fails is the server's
failure; when the program ended, its cause is `the package ended: <error output>`. The manager's one held session is
the one process of the server.

### D-5. The package of a registry entry

The client of the registry returns every package of an entry. The manager chooses, for an entry without a remote Duq
connects, the first in the order `pypi`, `npm` that speaks `stdio` and whose every required argument has a value: the
declared `value`, else the declared `default`, without a placeholder. An argument without one that is not required is
left out; a named one is its name, then its value.

The variables are kept as `connectors.Header`: the declared value, else the default; one with a value is required, so it
is given; one that is neither is not given. From there the question for a key, its keeping and its sending are the code
of the headers.

### D-6. The same server

A server is the same as a kept one when it has the same address, or a package of the same type and identifier, whatever
its version. What the owner reads as the address is `runs beside Duq: <type> <identifier> <version>`; the card of a
tool names the identifier where it names the host.

### D-7. Tests

Unit: the choice, the texts and the variables in the manager over the doubles; the session in `mcp` over an SDK server
in memory; the client and the server of the service over `bufconn` with a start that starts nothing. `test/integration`:
the program killed with what it started. `test/compose`: the image and the service. Production: the scenarios without
`Pipeline:`.

## Risks / Trade-offs

- The packages of several servers run as one user in one container, so one can read what another was given → each is
  approved by the owner by its card, and nothing of Duq is there. A container per server needs Docker's socket.
- A package reaches the internet and the core's two ports → the node's port asks a key, the health has none to give.
- The first turn after a restart waits until the kept packages have started, a second or two each from the volume.
- The image grows from 60 to 300 MB → its lower layers are downloaded once.

## Migration Plan

`0009_connectors_package.sql` adds the column. The deployment starts the new service with an empty volume.
