# Architecture

Rules are numbered; cite the ID.

## Processes

| ID | Process | Runs where | Responsibility |
|---|---|---|---|
| P-1 | `duq` (core) | server, compose | The agent: all logic, one Go process; holds no key and starts no program |
| P-2 | Postgres | server, compose | The only store of state |
| P-3 | NATS JetStream | server, compose | The inbox; messages between the core and the gateway |
| P-4 | `duq-node` | any machine; a host service, not a container | Acts on the machine it runs on |
| P-5 | `duq-gateway` (gateway) | server, compose | The one door to the outside: the channels, the nodes, the key added to a call of the model provider; holds every key, sealed in P-2 |
| P-6 | `duq-engine` | server, compose; only for an engine with a vendor's runtime | Runs the vendor's runtime as its child, apart from every other process |

## Connections

P-1 to P-2 (SQL), to P-3 (NATS), to P-5 (HTTP, the call of the model provider, to which P-5 adds the key) and to
P-6 (gRPC, the call of a vendor's runtime). P-5 to the Telegram Bot API (HTTPS, long polling), to the model provider
(HTTPS), to P-2 (SQL) and to P-3 (NATS). P-6 to P-5 (gRPC on a Unix socket, its own secret), to its runtime (child
process, the runtime's protocol), and the runtime to its vendor (HTTPS). P-4 to P-5 (gRPC, one stream that P-4 opens,
with its key). P-1 reaches the outside and P-4 only through P-5. P-4 and P-6 have no connection to P-2 or P-3: P-3
is published on no host address, and P-6 shares a network with P-1 only.
Software outside this repository connects to Duq by MCP or by A2A, never over P-3.

## Rules

- **A-1** Duq is one agent with one conversation and one owner. Everything that makes it Duq lives in P-1: the
  journal, the context of every model call, the order of turns, compaction, memory, the choice of tools. None of it
  is left to a model runtime or its vendor.
- **A-2** P-1 has three layers. Ports: one package per boundary (`engine`, `channel`, `identity`, `journal`, `inbox`,
  `memory`, `tools`, `tasks`), holding interfaces and their value types. Application: `internal/agent`, the use cases.
  Adapters: one package per implementation, below its port (`internal/engine/antigravity`); an adapter of a store
  that a port declares lies below the name of what it stores (`internal/credentials/postgres` implements
  `engine.Credentials`). The application of P-5 is `internal/gateway`. The programs `cmd/duq`, `cmd/duq-gateway`, `cmd/duq-engine` and
  `cmd/duq-node` are composition roots: they read configuration,
  build adapters and hand them to the application.
- **A-3** Imports. `internal/dialog` imports the standard library only. A port package imports the standard library
  and `internal/dialog`. `internal/agent` imports the standard library, `internal/dialog` and port packages. An
  adapter imports its port, `internal/dialog`, `internal/bus`, `internal/gen` and its library; it imports no other
  adapter and not `internal/agent`. `internal/models` imports the standard library only. `cmd/duq-node` imports
  `internal/bus`, `internal/gen`, `internal/version`; nothing imports a `cmd` package. Third-party libraries: `pgx`
  only in `internal/journal/postgres`, `internal/credentials/postgres`, `internal/identity/postgres`,
  `internal/migrations`, `cmd/duq`; `nats.go`
  only in `internal/bus`, `internal/inbox/jetstream`, `cmd/duq`, `cmd/duq-node`; `telego` and `goldmark` only
  in `internal/channel/telegram`; the ACP library only in `internal/engine/antigravity`. The package `deploy` imports the
  standard library only. `internal/install`, a composition helper of `cmd/duq`, imports `deploy`,
  `internal/engine`, `internal/engine/registry`, `internal/channel`, `internal/channel/registry`,
  `internal/install/screen` and `golang.org/x/term`. A channel adapter is imported only by `internal/channel/registry`,
  as an engine adapter only by `internal/engine/registry`. The Charm stack (`charm.land/...`, `github.com/charmbracelet/...`) only in
  `internal/install/screen`, the installer's terminal. Tests may import anything. The linter enforces this rule.
- **A-4** A port is small: at most five methods. A capability that needs more from a boundary adds a new interface
  to the port package; it does not widen an interface unless every adapter implements the addition.
- **A-5** NATS is used only between P-1 and P-5 and for the inbox. gRPC carries the call of a vendor's runtime, which
  streams its answer, from P-1 to P-6, and the connections of P-4 and P-6 to P-5. Parts of one process call each other through ports.
- **A-6** All state is in Postgres. The journal, the table `events`, is the single source of truth of the
  conversation: rows are appended, never changed, never deleted. Every other view of the conversation is derived
  from it. After a restart a process reads its state from Postgres; there is no reconciliation step.
- **A-7** Everything that starts a turn (a message of a channel, a notification of a delegated task, a webhook, a
  reminder) is published to the inbox, the stream `DUQ_INBOX`. One consumer appends it to the journal. Turns run one
  at a time, in journal order.
- **A-8** The model is called by P-1. An engine without a vendor's runtime runs in P-1 and calls the provider at
  P-5's address without a key; P-5 adds the key. A vendor's runtime runs as the child of P-6, in a container that
  shares a network with P-1 only. A node runs no model.
- **A-9** Deployment is one static `deploy/compose.yaml`. A machine is set up and upgraded by `scripts/install.sh`, which runs
  `duq install`; production is deployed by `duq deploy <commit>`, a command of the program the installation already
  holds; the deployment key can run nothing else.
- **A-10** All configuration comes from one `.env` file; `deploy/.env.example` lists every variable. Every key and
  token of Duq (a channel's credential, what a sign-in hands to Duq, the hash of a node's key) is kept sealed in the
  table `secrets`, which only P-5 opens; `.env` holds the key that seals it, the database password and the key of
  the server's node. Who the owner is is kept in the database: no variable names a person.
- **A-11** The core talks to a model runtime only through the engine port, which is independent of any runtime and
  shaped for an engine that keeps no session: every call carries the whole context. A runtime's own session is a
  cache the adapter manages. No code outside an adapter depends on a specific runtime; switching the runtime is a
  configuration change. Engines: the Antigravity CLI and Claude, driven through the Claude Code CLI, by subscription;
  the native engine, by API, is the target. The vendor's built-in tools, system text, compaction and tool search are
  switched off.
- **A-12** P-4 runs as a host service with root rights, never inside a container. A tool with consequences is added
  only after the `owner-approval` capability exists.
- **A-13** A scenario is verified on the production installation against the real Telegram, the real engine runtimes
  and the real model provider before its change is archived. A defect found there is fixed before the capability is
  called done.
- **A-14** No program, server or file imitates a system outside this repository: no double, fake, stub or mock of
  Telegram, an engine runtime, a model provider, systemd, Docker or any other. An in-memory implementation of a port
  of this repository, kept in the package `<port>test` beside the port, is not such an imitation. CI never calls a
  real model or a real platform. Its tests are unit tests (one process; no database, broker, container, other
  program, network or sleep), except the integration tests of `test/integration` and `test/compose`, which start
  the Postgres, NATS and Docker Compose they need, once.
- **A-15** All code in this repository is Go.
- **A-16** Every message on the bus is a Protobuf message declared under `proto/` in a versioned package and
  carries the header `Duq-Request-Id`. A failed reply carries the header `Duq-Error`. A change that breaks a published
  message fails the pipeline.
- **A-17** Outward there are two protocols and no other: MCP for a tool that acts at once, A2A for a task handed to a
  system with its own agents, whose outcome returns through the inbox. A third-party MCP server is connected by its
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
  is; P-5 resolves the sender of every inbound message through the `identity` port before the message enters the
  inbox.

## Stack

| Concern | Choice |
|---|---|
| Language | Go |
| Database | Postgres 18 |
| Bus | NATS JetStream |
| Messages | Protobuf, checked by Buf |
| Specs | OpenSpec, schema `spec-driven` |
| Checks | `golangci-lint` (includes `gofmt` and `go vet`), `buf lint` and `buf breaking`, `govulncheck`, `go test -race`, `openspec validate --strict`, `gitleaks` |
| CI | GitHub Actions |

## Open questions

None.
