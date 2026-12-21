# Architecture

Rules are numbered; cite the ID.

## Processes

| ID | Process | Runs where | Responsibility |
|---|---|---|---|
| P-1 | `duq` (core) | server, compose | The agent, one Go process: all logic, the channels, the nodes' connections, and Duq's own keys, sealed in P-2 |
| P-2 | Postgres | server, compose | The only store of state |
| P-4 | `duq-node` | any machine; a host service, not a container | Acts on the machine it runs on |
| P-5 | `duq engine` | server, compose; only for an engine with a vendor's runtime | Runs the vendor's runtime as its child, apart from every other process |

P-3, the message bus, is gone with the bus; the numbers of the others are kept, as the rules and the specs cite them.

## Connections

P-1 to P-2 (SQL), to the Telegram Bot API (HTTPS, long polling), to the model provider (HTTPS) and
to P-5 (gRPC, the call of a vendor's runtime). P-5 to its runtime (child process, the runtime's protocol), and the
runtime to its vendor (HTTPS). P-4 to P-1 (gRPC, one stream that P-4 opens, with its key). P-4 and P-5 have no
connection to P-2: P-5, and the service `edge`, are each on a network of their own with P-1. P-1 to the MCP servers the owner connected, to their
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
  `secrets`, `nodes`, `tools`, `connectors`), holding interfaces, their value types and the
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
- **A-3** Imports, as the depguard rules of `.golangci.yaml` hold them; those rules are the one list of what each
  package imports. Every package under `internal/` and `cmd/` but `internal/gen` and the `<port>test` packages has a
  strict rule that allows exactly what it imports; a package without one may import no package of this module.
  - A port imports the standard library only; `internal/engine` also imports `internal/dialog` and `internal/tools`,
    and `internal/connectors` `internal/tools`. The application imports the ports, `internal/dialog` and
    `internal/approval`, never an adapter, and an adapter imports no application. A library is allowed only to the
    packages that speak it. An adapter is imported only by a composition root, by its port's registry or, when it is
    what several adapters of one port share, by those adapters. What an adapter declares (`internal/engine/adapter`,
    `internal/channel/adapter`) is imported only by the adapters and what they share, their registries,
    `internal/credentials/*`, `internal/install`, `internal/provision` and `cmd/duq`. Nothing imports a `cmd` package.
  - `internal/gen` and gRPC are imported only by the adapters of a gRPC service (`internal/engine/remote`,
    `internal/nodes/link`) and the composition roots.
  - Nothing under `internal/engine` or `internal/install` reads the machine's environment, and `internal/install`
    uses neither `http.DefaultTransport` nor `http.DefaultClient`: each takes them from what it is given.
  - Test files may import anything, but `os/exec` and `testcontainers-go` only in `test/integration` and
    `test/compose`.
  - Each package and what its rule allows (the `<port>test` packages, `internal/engine/process/processtest` and
    `internal/gen` have no rule and import what they need):
    - `deploy`, `internal/atomicfile`, `internal/channel`, `internal/command`, `internal/dialog`, `internal/identity`,
      `internal/journal`, `internal/models`, `internal/nodes`, `internal/secrets`, `internal/tools`, `internal/version`:
      the standard library.
    - `internal/engine`: the standard library; `internal/dialog`, `internal/tools`.
    - `internal/approval`, `internal/connectors`: the standard library; `internal/tools`.
    - `internal/environment`: the standard library; `github.com/caarlos0/env/v11`.
    - `internal/command/enginecommand`: the standard library; `internal/command`.
    - `internal/engine/transcript`: the standard library; `internal/dialog`, `internal/engine`.
    - `internal/engine/process`: the standard library; `internal/engine`, `internal/engine/adapter`, `internal/dialog`,
      `internal/engine/mcpbridge`, `internal/tools`.
    - `internal/credentials/store`: the standard library; `internal/engine/adapter`, `internal/secrets`.
    - `internal/credentials/file`: the standard library; `internal/atomicfile`, `internal/engine`,
      `internal/engine/adapter`.
    - `internal/api`: the standard library; `internal/connectors`, `internal/nodes`.
    - `internal/pairing`: the standard library; `internal/channel`, `internal/identity`.
    - `internal/discovery`: the standard library but `net`, `net/http`, `os`, `os/exec`, `database/sql`, `syscall`;
      `internal/tools`, `internal/toolschema`.
    - `internal/engine/adapter`: the standard library; `internal/engine`.
    - `internal/channel/adapter`: the standard library; `internal/channel`.
    - `internal/toolschema`: the standard library; `github.com/google/jsonschema-go/jsonschema`.
    - `internal/agent`: the standard library but `net`, `net/http`, `os`, `os/exec`, `database/sql`, `syscall`;
      `internal/approval`, `internal/channel`, `internal/command`, `internal/dialog`, `internal/engine`,
      `internal/identity`, `internal/journal`, `internal/tools`, `golang.org/x/sync/errgroup`.
    - `internal/engine/antigravity`: the standard library; `internal/atomicfile`, `internal/dialog`, `internal/engine`,
      `internal/engine/adapter`, `internal/engine/mcpbridge`, `internal/engine/process`, `internal/engine/transcript`,
      `internal/tools`, `github.com/coder/acp-go-sdk`.
    - `internal/engine/claude`: the standard library; `internal/atomicfile`, `internal/dialog`, `internal/engine`,
      `internal/engine/adapter`, `internal/engine/mcpbridge`, `internal/engine/process`, `internal/engine/transcript`,
      `internal/tools`, `github.com/charmbracelet/x/ansi`, `github.com/creack/pty`, `github.com/google/uuid`,
      `github.com/muesli/cancelreader`, `github.com/vito/midterm`, `golang.org/x/term`.
    - `internal/engine/mcpbridge`: the standard library; `internal/dialog`, `internal/tools`, `internal/version`,
      `github.com/modelcontextprotocol/go-sdk`.
    - `internal/engine/native`: the standard library; `internal/dialog`, `internal/engine`, `internal/engine/adapter`,
      `internal/engine/process`, `internal/tools`.
    - `internal/engine/registry`: the standard library; `internal/dialog`, `internal/engine`, `internal/engine/adapter`,
      `internal/engine/antigravity`, `internal/engine/claude`, `internal/engine/native`.
    - `internal/engine/remote`: the standard library; `internal/dialog`, `internal/engine`,
      `internal/gen/duq/engine/v1`, `internal/tools`, `google.golang.org/grpc`.
    - `internal/nodes/link`: the standard library; `internal/gen/duq/node/v1`, `internal/nodes`, `internal/secrets`,
      `google.golang.org/grpc`, `github.com/jhump/grpctunnel`.
    - `internal/secrets/postgres`: the standard library; `internal/secrets`, `github.com/jackc/pgx/v5`,
      `golang.org/x/crypto/chacha20poly1305`.
    - `internal/identity/postgres`: the standard library; `internal/identity`, `github.com/jackc/pgx/v5`.
    - `internal/journal/postgres`: the standard library; `internal/journal`, `github.com/jackc/pgx/v5`.
    - `internal/connectors/postgres`: the standard library; `internal/connectors`, `github.com/jackc/pgx/v5`.
    - `internal/migrations`: the standard library; `github.com/jackc/pgx/v5`, `github.com/pressly/goose/v3`.
    - `internal/channel/telegram`: the standard library; `internal/channel`, `internal/channel/adapter`,
      `internal/environment`, `github.com/mymmrac/telego`, `github.com/cenkalti/backoff/v5`.
    - `internal/channel/registry`: the standard library; `internal/channel/adapter`, `internal/channel/telegram`.
    - `internal/connectors/manager`: the standard library; `internal/command`, `internal/connectors`,
      `internal/secrets`, `internal/tools`, `internal/toolschema`.
    - `internal/connectors/mcp`: the standard library; `internal/connectors`, `internal/tools`, `internal/version`,
      `github.com/modelcontextprotocol/go-sdk`, `golang.org/x/oauth2`.
    - `internal/connectors/registry`: the standard library; `internal/connectors`.
    - `internal/install`: the standard library but `os/exec`, `net`, `net/http`; `deploy`, `internal/atomicfile`,
      `internal/channel`, `internal/channel/adapter`, `internal/engine`, `internal/engine/adapter`,
      `internal/nodes`, `internal/publicaddress`.
    - `internal/install/compose`: the standard library; `internal/atomicfile`, `internal/install`.
    - `internal/provision`: the standard library; `internal/engine`, `internal/engine/adapter`, `internal/install`,
      `internal/nodes`, `internal/secrets`.
    - `internal/publicaddress`: the standard library.
    - `internal/install/screen`: the standard library; `internal/install`, `charm.land/huh/v2`,
      `charm.land/bubbletea/v2`, `charm.land/bubbles/v2`, `charm.land/lipgloss/v2`,
      `github.com/charmbracelet/colorprofile`, `github.com/boombuler/barcode`, `golang.org/x/term`.
    - `cmd/duq-node`: the standard library; `internal/atomicfile`, `internal/environment`, `internal/node`,
      `internal/nodes`, `internal/version`, `google.golang.org/grpc`.
    - `internal/node`: of the standard library only `context`, `errors`, `fmt`, `log/slog`, `sync`,
      `sync/atomic`, `time`; `internal/gen/...`, `google.golang.org/grpc`, `github.com/jhump/grpctunnel`,
      `github.com/cenkalti/backoff/v5`.
    - `cmd/duq`: the standard library; `internal/agent`, `internal/api`, `internal/approval`, `internal/channel`,
      `internal/channel/adapter`, `internal/channel/registry`, `internal/command/enginecommand`, `internal/connectors`,
      `internal/connectors/manager`, `internal/connectors/mcp`, `internal/connectors/postgres`,
      `internal/connectors/registry`, `internal/credentials/file`, `internal/credentials/store`, `internal/discovery`,
      `internal/engine`, `internal/engine/adapter`, `internal/engine/registry`, `internal/engine/remote`,
      `internal/environment`, `internal/gen/duq/engine/v1`, `internal/gen/duq/node/v1`, `internal/identity`,
      `internal/identity/postgres`, `internal/install`, `internal/install/compose`, `internal/install/screen`,
      `internal/provision`, `internal/publicaddress`, `internal/journal`, `internal/journal/postgres`,
      `internal/migrations`, `internal/models`, `internal/nodes`, `internal/nodes/link`, `internal/pairing`,
      `internal/secrets`, `internal/secrets/postgres`, `internal/tools`, `internal/version`, `code.dny.dev/ssrf`,
      `github.com/jackc/pgx/v5`, `google.golang.org/grpc`.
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
- **A-16** Every message on a gRPC stream is a Protobuf message declared under `proto/` in a versioned package, but
  the frames of the tunnel of the nodes, which are the library's (`grpctunnel.v1`). A change that breaks a published
  message fails the pipeline.
- **A-17** Outward there are two protocols and no other: MCP for a tool that acts at once, A2A for a task handed to a
  system with its own agents, whose outcome returns as an input of the journal. A third-party MCP server is connected by its
  address, without code. Skills follow the Agent Skills format. There is no plugin format of Duq's own.
- **A-18** Nothing polls. A thing that happens later arrives as an event. The one exception is the long polling of an
  outside API that offers nothing else, named in the design of its change, as the Telegram Bot API's `getUpdates`.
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
