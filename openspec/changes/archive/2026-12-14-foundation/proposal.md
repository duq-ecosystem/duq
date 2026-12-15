# Proposal

## Why

The repository holds documents and no code. Before the first user-facing capability (`telegram-text-turn`) can be
written, the processes of the target architecture (`docs/architecture.md`, P-1 to P-4) must exist, start with one
command, see each other, be checked on every push, and be deployable to a server.

## What Changes

- Add the Go module `github.com/duq-ecosystem/duq` with two programs: `duq` (core, P-1) and `duq-node` (node, P-4).
- Add `compose.yaml` that starts Postgres (P-2), NATS JetStream (P-3), and the core from one `.env` file, with bounded
  container logs, and `.env.example` that lists every variable.
- The core answers `GET /health` (its own state and the state of its two dependencies) and `GET /nodes/{name}` (asks a
  node over the bus and returns its answer), and gives every HTTP request an identifier that travels to the node.
- Add the bus message contract: Protobuf messages under `proto/`, checked by Buf for style and for breaking changes;
  the request identifier and the error of a reply travel in message headers.
- The node connects to the bus, answers information requests addressed to its name, reports readiness to systemd,
  and installs itself as a root host service with `duq-node install`.
- Add the repository pipeline as a GitHub Actions workflow that runs on every push to `master` and every pull
  request: linter with the project rules, message contract, vulnerability scan, all tests under the race detector
  with an 80 percent coverage minimum, spec validation, secret scan. Only maintained, standard tools; no checking
  programs of our own.
- Publish the tested container image on every green push to `master`, then deploy it to the production server and
  verify it there.
- Pin every GitHub Action by commit hash and every container image by digest.
- Add `README.md`; fill the `Commands` section of `AGENTS.md`; align `AGENTS.md` and `docs/architecture.md` with what
  this change introduces, including the new rule A-16 (see `design.md`, decision D-14).

What the operator observes after this change: on a machine with Docker, `docker compose up -d --wait` with a filled-in
`.env` returns success; `curl http://127.0.0.1:$DUQ_HTTP_PORT/health` returns `200`; after the node install command,
`curl http://127.0.0.1:$DUQ_HTTP_PORT/nodes/<name>` returns the node's name and version. What the developer observes:
a push to `master` that passes every check is running on the production server a few minutes later; a push that
breaks a rule is red and names the rule.

### Stored

No tables. Two Docker volumes, both required by the processes that own them: `postgres-data` (Postgres data
directory) and `nats-data` (JetStream store directory).

### Deliberately absent

Database migrations and any table; JetStream streams and consumers; bus authentication and TLS; nodes on machines
other than the server; any registry or stored state of nodes; the model engine interface and its conformance suite;
Telegram; metrics and tracing beyond the request identifier; caching of health results; timeouts and retries of our
own; node support for Windows and Android; a local pre-commit hook; an automated rollback; a default build revision;
build tags; Semgrep rules; automatic dependency updates; `SECURITY.md` and `CONTRIBUTING.md`; a pipeline proof that
a test was red before its code (the reviewer of the diff checks it). Each arrives with the change that needs it.

## Capabilities

### New Capabilities

- `foundation`: the processes of the system start from one command and one configuration file, report their state,
  reach each other over the bus, and are checked and published by the repository pipeline.

### Modified Capabilities

None.

## Impact

- New code: `cmd/duq`, `cmd/duq-node`, `internal/`, `proto/`, `test/`.
- New files: `go.mod`, `go.sum`, `tools/deps/go.mod`, `tools/gitleaks/go.mod` with their `go.sum`, `Dockerfile`,
  `.dockerignore`, `compose.yaml`, `.env.example`, `.gitignore`, `.golangci.yml`, `buf.yaml`, `buf.gen.yaml`,
  `.github/workflows/ci.yaml`, `README.md`.
- Changed documents: `AGENTS.md`, `docs/architecture.md`; `docs/capabilities.md` (status of `foundation`) when the
  change is archived.
- New dependencies: `github.com/jackc/pgx/v5`, `github.com/nats-io/nats.go`, `google.golang.org/protobuf`,
  `github.com/caarlos0/env/v11`; for tests only: `github.com/testcontainers/testcontainers-go` with its `postgres`
  and `nats` modules. Development tools, pinned in the separate modules `tools/deps` and `tools/gitleaks`: Buf,
  `govulncheck`, `golangci-lint`, gitleaks. OpenSpec runs through `npx` at a fixed version.
- External systems: GitHub Actions, GitHub Container Registry (`ghcr.io/duq-ecosystem/duq`), repository secret
  scanning with push protection, the production server (reached over SSH with a key held in the repository's
  `production` environment).
