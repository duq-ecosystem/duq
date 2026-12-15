# Architecture

Status: DRAFT. Nothing is built yet. Section "Open questions" lists what is not decided; do not assume an answer.

Shape: a modular monolith plus a small number of separate processes. Rules are numbered; cite the ID.

## Processes

| ID | Process | Runs where | Responsibility |
|---|---|---|---|
| P-1 | `duq` (core) | server, compose | All assistant logic, as modules in one Go process |
| P-2 | Postgres | server, compose | The only store of state |
| P-3 | NATS JetStream | server, compose | Messages between processes |
| P-4 | `duq-node` | any machine: server, PC, phone; a host service, not a container | Holds the model session; acts on the machine it runs on |

Planned later, each by its own change: a secrets gateway (outbound proxy that injects secrets, so that no other
process holds them); long-term memory.

Software outside this repository connects to Duq only as a separate process over P-3.

## Connections

| From | To | Transport |
|---|---|---|
| P-1 | Telegram Bot API | HTTPS, long polling |
| P-1 | P-2 | SQL |
| P-1 | P-3 | NATS |
| P-4 | P-3 | NATS |
| P-4 | model provider | provider API |

There is no direct connection between P-1 and P-4, and none between P-4 and P-2.

```mermaid
flowchart LR
    user([User]) --> tg[Telegram Bot API]
    core["P-1 duq core"] -- long polling --> tg
    core --- db[(P-2 Postgres)]
    core --- bus{{P-3 NATS JetStream}}
    bus --- node["P-4 duq-node"]
    node --> llm[Model provider]
```

## Rules

- **A-1** A new separate process is allowed only for a real boundary: another machine, an external runtime, or data
  that must be isolated. Otherwise the logic is a module of P-1.
- **A-2** A module owns its tables. A module never reads or writes another module's tables. Instead: call the owning
  module's interface.
- **A-3** Inside P-1, a command or a query is a direct call through the target module's interface (port).
- **A-4** Inside P-1, a fact is an in-process event; its handlers run in the same database transaction as the action
  that produced it.
- **A-5** NATS is used only across process boundaries: P-1 ↔ P-4, P-1 ↔ external processes, input from outside. Never use NATS
  between modules of P-1. Instead: A-3 or A-4.
- **A-6** All state is in Postgres. A state machine is a table of transitions. After a restart a process reads its
  state from Postgres; there is no reconciliation step.
- **A-7** A user message becomes a row in the turn queue, the table `turns`. At most one turn runs per chat at a time.
- **A-8** The model session lives in P-4. P-1 asks a node over NATS to run a turn (request `duq.node.<name>.turn`);
  the node publishes the progress of the turn on `duq.turn.<turn id>.delta`, its outcome as a JetStream event on
  `duq.turn.<turn id>.done`, and each start as a JetStream event on `duq.node.<name>.ready`; P-1 delivers the answer
  to the channel.
- **A-11** P-4 talks to a model runtime only through one engine interface that is independent of any runtime. Each
  runtime (Antigravity CLI, Claude Agent SDK, the native engine) is an adapter behind that interface. No code outside
  an adapter may depend on a specific runtime. Switching the runtime is a configuration change, not a code change.
  Adapter order, each by its own change: Antigravity CLI, then the native engine, then Claude Agent SDK.
- **A-13** There is exactly one engine conformance suite: a set of tests written against the engine interface only.
  CI runs the whole suite against every adapter. An adapter is accepted only when the whole suite passes on it. A
  capability that goes through the engine is done only when its scenarios are in the suite and pass on every adapter.
  A test that names a specific adapter, or is skipped for one, is a defect.
- **A-14** CI never calls a real model. In the conformance suite each adapter runs against a recorded double of its
  runtime, placed at the adapter's outermost boundary: a fake executable for a CLI runtime, a fake HTTP server for an
  API runtime. The adapter code under test is the real code, unchanged.
- **A-12** P-4 runs as a host service with root rights, never inside a container: it must control the whole machine
  (services, containers, files, packages, network). A model command on a node is a root command on that machine;
  tools with consequences are added only after the `owner-approval` capability exists.
- **A-15** All code in this repository is Go. A process in another language is allowed only when its change names the
  reason.
- **A-9** Deployment is one static `compose.yaml` in the repository: `docker compose pull`, then
  `docker compose up -d --wait`. No generated manifests: the only deployment logic is the fixed
  list of commands in `deploy/deploy.sh`, which the pipeline's deployment job runs on the server for every green push
  to `master`; the deployment key can run nothing else. The node is installed on the host by two commands:
  `docker compose cp` of `duq-node` from the `duq` service, then `duq-node install`.
- **A-10** All configuration and secrets come from one `.env` file. `.env.example` lists every variable. The node's
  service unit reads the same file.
- **A-16** Every message on the bus is a Protobuf message declared under `proto/` in a versioned package, and every
  request carries the header `Duq-Request-Id`. A failed reply carries the header `Duq-Error`. A change that breaks a
  published message fails the pipeline.
- **A-17** The owner talks to one lead agent. The lead's context holds the conversation and nothing of the work
  done for it: the work of a subject area is done by that area's specialist.
- **A-18** A specialist runs in an engine session of its own, with its own instructions, and returns one short
  result. Nothing else of its work enters the lead's context. A specialist does not see the conversation; what it
  needs is in the task the lead writes.
- **A-19** Specialists do not talk to each other and do not delegate. Delegation is for a task that stands on its
  own; work whose parts depend on each other stays with one agent.
- **A-20** An agent's context names what exists and loads the detail when it is needed: the lead sees one line per
  domain, a specialist sees one line per skill of its domain.
- **A-21** Duq is extended by domains, without code and without rebuilding: a domain is a directory with a
  description, the specialist's instructions, and the addresses of its tool servers. Tools reach an engine only
  through the Model Context Protocol. The domains Duq ships have the same form as an added one.

## Stack

| Concern | Choice |
|---|---|
| Language | Go |
| Database | Postgres 18 |
| Bus | NATS JetStream |
| Messages | Protobuf, checked by Buf |
| Specs | OpenSpec, schema `spec-driven` |
| Checks | `golangci-lint` (includes `gofmt` and `go vet`), `buf lint` and `buf breaking`, `govulncheck`, `go test -race` with an 80 percent coverage minimum, `openspec validate --strict`, `gitleaks` |
| CI | GitHub Actions |

## Open questions

None.
