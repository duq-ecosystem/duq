# Architecture

Rules are numbered; cite the ID.

## Processes

| ID | Process | Runs where | Responsibility |
|---|---|---|---|
| P-1 | `duq` (core) | server, compose | The agent, one Go process: all logic, the channels, the nodes' connections, and Duq's own keys, sealed in P-2 |
| P-2 | Postgres | server, compose | The only store of state |
| P-4 | `duq-node` | any machine; a host service, not a container | Acts on the machine it runs on |
| P-5 | `duq engine` | server, compose; only for an engine with a vendor's runtime | Runs the vendor's runtime as its child, apart from every other process |

## Connections

P-1 to P-2 (SQL), to the Telegram Bot API (HTTPS, long polling), to the model provider (HTTPS) and
to P-5 (gRPC, the call of a vendor's runtime). P-5 to its runtime (child process, the runtime's protocol), and the
runtime to its vendor (HTTPS). P-4 to P-1 (gRPC, one stream that P-4 opens, with its key). P-4 and P-5 have no
connection to P-2: P-5 is on a network of its own with P-1. P-1 to the MCP servers the owner connected, to their
authorization servers and to the MCP Registry (HTTPS), only at public addresses: the dialer of these connections
refuses a loopback, private, link-local, unspecified or multicast address. The owner's browser and the authorization servers to P-1's public listener at
`DUQ_PUBLIC_ADDR` (HTTPS at the public address `DUQ_PUBLIC_URL`, taken by the service `edge`, Caddy, or by the
owner's own web server, and forwarded as HTTP to the public port on the loopback); it serves `GET /oauth/client.json`
and `GET /oauth/callback` and nothing else. The stack has no message broker. Software outside this repository
connects to Duq by MCP or by A2A.

## Rules

- **A-1** Duq is one agent with one conversation and one owner. Everything that makes it Duq lives in P-1: the
  journal, the context of every model call, the order of turns, compaction, memory, the choice of tools. None of it
  is left to a model runtime or its vendor.
- **A-2** P-1 has three layers. Ports: one package per boundary (`engine`, `channel`, `command`, `identity`, `journal`,
  `secrets`, `nodes`, `memory`, `tools`, `tasks`, `connectors`), holding interfaces, their value types and the
  constructors of those values, and no logic of its adapters. A port holds only what the application asks of it; what
  an adapter declares to the composition root and the installer, how it is built, configured, set up and signed in,
  lies in a package below the port that the application does not import (`internal/engine/adapter`,
  `internal/channel/adapter`). Application: `internal/agent`, the use cases;
  `internal/connectors/manager`, the application of the connectors; `internal/pairing`, the pairing of the owner.
  Adapters: one package per implementation, below its port (`internal/engine/antigravity`); what several adapters of
  one port share lies in a package below the port that only those adapters import (`internal/engine/process`); an
  adapter of a store that a port declares lies below the name of what it stores (`internal/secrets/postgres`
  implements `secrets.Store`); `internal/api` is the inbound HTTP adapter of the core, and a command of the core is a
  value of the port `command` the application is given (`internal/command/enginecommand`). The programs `cmd/duq` and
  `cmd/duq-node` are composition roots: they read configuration, build adapters and hand them to the application, and
  hold no use case; where an engine's sign-in is kept is decided in one function of `cmd/duq`. `internal/install` is
  a composition helper of `cmd/duq`: it reaches the environment and the network only through its options.
- **A-3** Imports, as the linter enforces them. Tests may import anything but what the last sentence names.
  - `internal/dialog`, `internal/models`, `internal/command` and the package `deploy` import the standard library only.
    The ports `internal/channel`, `internal/identity`, `internal/journal`, `internal/nodes`, `internal/secrets` and
    `internal/tools` import the standard library and `internal/dialog`;
    `internal/engine` also imports `internal/tools`; `internal/connectors` imports the standard library and
    `internal/tools`. `internal/engine/adapter` imports the standard library and `internal/engine`;
    `internal/channel/adapter` the standard library and `internal/channel`. The entities, the ports and the
    applications (`internal/dialog`, every port, `internal/agent`, `internal/approval`, `internal/discovery`,
    `internal/connectors/manager`) import none of `net`, `net/http`, `os`, `os/exec`, `database/sql` and `syscall`.
  - `internal/agent` imports the standard library, `internal/dialog`, `internal/approval` and the ports `engine`,
    `channel`, `command`, `identity`, `journal`, `memory`, `tools` and `tasks`. `internal/approval` imports the
    standard library and `internal/tools`, and is imported only by `cmd/duq` and `internal/agent`.
    `internal/connectors/manager` imports the standard library, `internal/connectors`, `internal/command`,
    `internal/secrets`, `internal/tools` and `internal/toolschema`. `internal/pairing` imports the standard library,
    `internal/channel` and `internal/identity`. `internal/discovery` imports the standard library, `internal/tools`
    and `internal/toolschema`. `internal/toolschema` imports the standard library and
    `github.com/google/jsonschema-go/jsonschema`, and is imported only by `internal/discovery` and
    `internal/connectors/manager`. `internal/command/enginecommand` imports the standard library and
    `internal/command`.
  - Engine adapters, besides the standard library, `internal/engine`, `internal/engine/adapter`, `internal/dialog` and
    `internal/tools`:
    `internal/engine/native` imports `internal/engine/process`; `internal/engine/claude` imports
    `internal/engine/process`, `internal/engine/mcpbridge`, `internal/engine/transcript`, `internal/atomicfile`,
    `github.com/creack/pty`, `github.com/muesli/cancelreader`, `github.com/vito/midterm` and `golang.org/x/term`;
    `internal/engine/antigravity` imports `internal/engine/process`, `internal/engine/mcpbridge`,
    `internal/engine/transcript`, `internal/atomicfile`, `internal/gen` and the ACP library;
    `internal/engine/remote` imports `internal/gen` and gRPC. `internal/engine/mcpbridge` imports the standard
    library, `internal/dialog`, `internal/tools` and `github.com/modelcontextprotocol/go-sdk`;
    `internal/engine/transcript` the standard library, `internal/dialog` and `internal/engine`;
    `internal/engine/process` the standard library and `internal/engine`. `internal/engine/mcpbridge` and
    `internal/engine/transcript` are imported only by `internal/engine/claude` and `internal/engine/antigravity`;
    `internal/engine/process` only by those two and `internal/engine/native`. An engine adapter is imported only by
    `internal/engine/registry`; nothing under `internal/engine` calls `os.Environ`, `os.Getenv` or `os.LookupEnv`: an
    engine adapter reads nothing of the machine's environment past its configuration.
  - Other adapters: `internal/channel/telegram` imports the standard library, `internal/channel`, `internal/dialog`,
    `internal/channel/adapter`, `internal/gen`, `internal/environment`, `telego` and `github.com/cenkalti/backoff/v5`,
    and is imported only by `internal/channel/registry`, which imports the standard library, `internal/channel/adapter`
    and it. `internal/credentials/store` imports the standard library, `internal/engine/adapter` and `internal/secrets`.
    `internal/secrets/postgres` imports the standard library, `internal/secrets`, `pgx` and
    `golang.org/x/crypto/chacha20poly1305`; `internal/identity/postgres` the standard library, `internal/identity`
    and `pgx`; `internal/journal/postgres` the standard library, `internal/journal`, `internal/dialog`,
    `internal/gen` and `pgx`; `internal/connectors/postgres` the standard library, `internal/connectors` and `pgx`.
    `internal/connectors/mcp` imports the standard library, `internal/connectors`, `internal/tools`,
    `internal/version`, `github.com/modelcontextprotocol/go-sdk` and `golang.org/x/oauth2`;
    `internal/connectors/registry` the standard library and `internal/connectors`. `internal/api` imports the
    standard library, `internal/connectors` and `internal/nodes`.
  - `internal/install` imports the standard library, `deploy`, `internal/atomicfile`, `internal/engine/adapter`,
    `internal/engine/registry`, `internal/channel/adapter`, `internal/channel/registry`, `internal/install/screen` and
    `golang.org/x/term`; it calls none of `os.Environ`, `os.Getenv` and `os.LookupEnv` and uses neither
    `http.DefaultTransport` nor `http.DefaultClient`. `internal/install/screen` imports the standard library, the Charm stack (`charm.land/...`,
    `github.com/charmbracelet/colorprofile`), `github.com/boombuler/barcode` and `golang.org/x/term`.
    `cmd/duq-node` imports, of this repository, `internal/atomicfile`, `internal/gen`, `internal/version`,
    `internal/environment` and `internal/nodes`.
  - Imported only by `cmd/duq`: `internal/credentials/store`, `internal/credentials/file`, `internal/api`,
    `internal/discovery`, `internal/pairing`, `internal/nodes/link`, `internal/connectors/manager`,
    `internal/connectors/mcp` and `internal/connectors/registry`; also by `test/integration`:
    `internal/secrets/postgres` and `internal/connectors/postgres`. Nothing imports a `cmd` package.
  - Third-party libraries: `pgx` only in `internal/journal/postgres`, `internal/secrets/postgres`,
    `internal/identity/postgres`, `internal/connectors/postgres`, `internal/migrations` and `cmd/duq`; no client of
    a message broker; `telego` only in `internal/channel/telegram`; the ACP library only in
    `internal/engine/antigravity`; `github.com/modelcontextprotocol/go-sdk` only in `internal/engine/mcpbridge` and
    `internal/connectors/mcp`; the Charm stack only in `internal/install/screen`.
  - The `<port>test` packages are imported by test files only; `os/exec` and `testcontainers-go` only by the tests
    of `test/integration` and `test/compose`.
- **A-4** A port is small: at most five methods. A capability that needs more from a boundary adds a new interface
  to the port package; it does not widen an interface unless every adapter implements the addition.
- **A-5** gRPC carries the call of a vendor's runtime, which streams its answer, from P-1 to P-5, and the stream a
  node opens to P-1. There is no message broker. Parts of one process call each other through ports.
- **A-6** All state is in Postgres. The journal, the table `events`, is the single source of truth of the
  conversation: rows are appended, never changed, never deleted. Every other view of the conversation is derived
  from it. After a restart a process reads its state from Postgres; there is no reconciliation step. The one
  exception is a vendor's runtime: its own files and its sign-in are its own and lie in its volume.
- **A-7** Everything that starts a turn (a message of a channel, a notification of a delegated task, a webhook, a
  reminder) is appended by P-1 to the journal as one `input.received` that names its kind; the journal is the queue
  of inputs, and an origin it holds is a repeat. Turns run one at a time, in journal order.
- **A-8** The model is called by P-1: in its own process for an engine without a vendor's runtime, through P-5 for
  an engine with one. A vendor's runtime is somebody else's program: it runs as the child of P-5, in a container
  that holds no key, address or password of Duq and has no route to P-2. A node runs no model.
- **A-9** Deployment is one static `deploy/compose.yaml`. A machine is set up and upgraded by `scripts/install.sh`, which runs
  `duq install`; production is deployed by `duq deploy <commit>`, a command of the program the installation already
  holds; the deployment key can run nothing else.
- **A-10** All configuration comes from one `.env` file; `deploy/.env.example` lists every variable. Duq keeps its
  own keys itself: every key it presents to the outside (a channel's credential, a provider's key) and the hash of a
  node's key are sealed in the table `secrets`, behind the port `secrets`; `.env` holds the key that seals it, the
  database password and the key of the server's node. Who the owner is is kept in the database: no variable names a
  person.
- **A-11** The core talks to a model runtime only through the engine port, which is independent of any runtime and
  shaped for an engine that keeps no session: every call carries the whole context. A runtime's own session is a
  cache the adapter manages. No code outside an adapter depends on a specific runtime; switching the runtime is a
  configuration change. Engines: the Antigravity CLI and Claude, driven through the Claude Code CLI, by subscription;
  the native engine, by API, is the target. The vendor's built-in tools, system text, compaction and tool search are
  switched off.
- **A-12** P-4 runs as a host service with root rights, never inside a container. Every tool call from every engine
  (including runtime adapters serving tools over the loopback MCP bridge `internal/engine/mcpbridge` built on
  `github.com/modelcontextprotocol/go-sdk`) passes through `internal/approval`; a tool marked with consequences runs
  only after the owner's explicit confirmation (`owner-approval`). A tool of a connected server is not listed to the
  model: `internal/discovery` over the gate's view of a step finds it by `tool_search` and calls it by `tool_call`,
  which reaches the gate as the tool it names (`tool-discovery`).
- **A-13** A scenario is verified on the production installation against the real Telegram, the real engine runtimes
  and the real model provider before its change is archived. A defect found there is fixed before the capability is
  called done.
- **A-14** The working code holds no stub: nothing a program of Duq is built from imitates a system outside this
  repository (Telegram, an engine runtime, a model provider, systemd, Docker or any other). The rule is about the
  working code, not about tests: a test answers for an outside system with what the test prepares, through the
  `http.RoundTripper` or the in-memory port it gives the code. CI never calls a
  real model or a real platform. Its tests are unit tests (one process; no database, broker, container, other
  program, network or sleep), except the integration tests of `test/integration` and `test/compose`, which start
  the Postgres and Docker Compose they need, once.
- **A-15** All code in this repository is Go.
- **A-16** Every message on a gRPC stream is a Protobuf message declared under `proto/` in a versioned package. A
  change that breaks a published message fails the pipeline.
- **A-17** Outward there are two protocols and no other: MCP for a tool that acts at once, A2A for a task handed to a
  system with its own agents, whose outcome returns as an input of the journal. A third-party MCP server is connected by its
  address, without code. Skills follow the Agent Skills format. There is no plugin format of Duq's own.
- **A-18** Nothing polls. A thing that happens later arrives as an event.
- **A-19** Where an industry standard or a maintained library exists, it is used: OpenTelemetry for telemetry and for
  the form of a model message, MCP, A2A, Agent Skills. The OpenTelemetry API is the telemetry port; Duq declares none
  of its own.
- **A-20** Long-term memory is behind the `memory` port; Hindsight is the main provider; another provider is another
  adapter. Memory is not part of the context assembly of A-1 until its capability says how.
- **A-21** The task board is a third-party tracker reached by MCP. Duq keeps no board of its own.
- **A-22** `models.json` is the one place that names a model: for each of the levels `default`, `cheap` and `strong`,
  the model of every engine adapter. The core calls the model of the level `default`; no model is configured.
- **A-23** A platform's identifier is never the key of a person: a person is a user of the `identity` port, and a
  platform's identifier is the key of that person's account in a channel. A channel adapter does not know who the owner
  is; the application resolves the sender of every inbound message through the `identity` port before the message is appended to
  the journal.
- **A-24** Duq is one whole: the brain, its keys and its doors are one process. Everything that talks to people is
  an adapter of the port `channel`, everything that acts on a machine is a node behind the port `nodes`, every key is
  behind the port `secrets`; adding a channel, a node or a key adds an adapter or a row, never a process.

## Stack

| Concern | Choice |
|---|---|
| Language | Go |
| Database | Postgres 18 |
| Messages | Protobuf, checked by Buf |
| Specs | OpenSpec, schema `spec-driven` |
| Checks | `golangci-lint` (includes `gofmt` and `go vet`), `buf lint` and `buf breaking`, `govulncheck`, `go test -race`, `openspec validate --strict`, `gitleaks` |
| CI | GitHub Actions |

## Open questions

None.
