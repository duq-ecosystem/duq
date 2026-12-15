# AGENTS.md

## Project overview

Duq is a self-hosted personal AI assistant. The user talks to it in Telegram; it remembers, uses tools, and acts on
the user's devices. Any developer can deploy it on their own server. Licensed under Apache-2.0.

Development is spec-driven: every capability is specified as an OpenSpec change before any code is written.

## Repository structure

| Path | Contents | Read when |
|---|---|---|
| `docs/architecture.md` | Processes, connections, architecture rules `A-*`, open questions `Q-*` | Before any design or code decision |
| `docs/capabilities.md` | Capability map with IDs, order, and status | To find a capability or its ID |
| `openspec/specs/<capability>/spec.md` | Current requirements of a capability | Before touching that capability |
| `openspec/changes/<change>/` | A change in progress: `proposal.md`, spec delta, `tasks.md`, optional `design.md` | While working on that change |
| `.agents/skills/`, `.claude/skills/` | OpenSpec skills: `openspec-propose`, `openspec-apply-change`, `openspec-verify-change`, `openspec-archive-change` | To run a workflow step |
| `cmd/duq/main.go` | Core entry point: `duq` (run) and `duq healthcheck` | Changing how the core starts |
| `cmd/duq-node/main.go` | Node entry point: `duq-node` (run) and `duq-node install` | Changing how the node starts |
| `internal/version` | `var Revision string`, set at build time | Never edited |
| `internal/bus` | Bus connection, subjects, headers, request and reply helpers | Sending or receiving a bus message |
| `internal/core` | Core configuration, HTTP server, handlers, healthcheck client | Working on the core |
| `internal/node` | Node configuration, information responder, readiness notification, installer | Working on the node |
| `internal/gen` | Go code generated from `proto/` | Never edited by hand |
| `internal/migrations` | Embedded goose SQL migrations of the core's database, applied at start | Adding or changing a table |
| `internal/telegram` | Telegram client: polling loop, sending, splitting of long answers | Changing how the core talks to Telegram |
| `internal/turns` | Tables `turns` and `sessions`, the turn state machine, the runner | Changing how a message becomes an answer |
| `internal/agents` | The lead's instructions and the built-in domains | Adding or changing a domain |
| `internal/engine` | The engine interface (`A-11`); `internal/engine/registry` lists the adapters | Changing what every adapter offers |
| `internal/engine/agy` | The Antigravity CLI adapter | Changing how the node talks to the Antigravity CLI |
| `proto/` | Protobuf message declarations | Adding or changing a bus message |
| `tools/deps/go.mod`, `tools/gitleaks/go.mod` | Separate modules that pin the versions of the development tools | Updating a tool |
| `test/e2e` | Black-box tests of the built programs | Writing a scenario test |
| `test/conformance` | The engine conformance suite (`A-13`), run against every registered adapter | Writing an engine scenario test |
| `test/doubles/telegram`, `test/doubles/agy` | The Telegram double and the Antigravity CLI double; `testdata` holds a recorded real session | Writing a test that talks to Telegram or to an engine |
| `test/doubles/tools` | The double of a domain's tool server | Writing a test that calls a domain's tool |
| `test/compose` | Tests of the image and of the stack started by `docker compose` | Changing `compose.yaml` or `Dockerfile` |
| `deploy/deploy.sh` | The deployment commands the production server runs | Changing how a push reaches production |

## Commands

```
go build ./...                                                     # compile and type-check
go tool -modfile=tools/deps/go.mod golangci-lint run               # lint, format, architecture rules
go tool -modfile=tools/deps/go.mod buf lint
go tool -modfile=tools/deps/go.mod buf generate                    # after any change under proto/
go tool -modfile=tools/deps/go.mod govulncheck ./...
go tool -modfile=tools/gitleaks/go.mod gitleaks git .
go test -race -count=1 -p 1 ./...                                  # all tests; needs Docker and gcc
npx --yes @fission-ai/openspec@2.4.1 validate --all --strict
docker compose up -d --wait                                        # run the stack from .env
```

## Workflow

1. One change delivers one capability from `docs/capabilities.md`. The change name is the capability ID.
2. `openspec-propose` writes the change. It is approved before any code is written.
3. `openspec-apply-change` implements it by TDD: a failing end-to-end test of the scenario, then the minimum code that
   makes it pass, then refactoring. A test is named after its scenario: `Test` plus the scenario title in CamelCase.
4. `openspec-verify-change` checks that the code does exactly what the spec says and nothing more.
5. `openspec-archive-change` moves the requirements into `openspec/specs/`.

A change must leave an implementer with no open question. Its spec delta states what the user observes; its proposal
states what is stored (every table, with the reason it exists) and what is deliberately absent; its design names every
mechanism. Every requirement has at least one scenario. Scenario titles are unique; a scenario is executed by a Go test
named after it, or, when its title starts with `Pipeline:`, by a pipeline run.

## Boundaries

**Always:**

- Work inside one OpenSpec change. No change directory — no code edit.
- Implement only what the approved spec delta and `tasks.md` state.
- Write the failing test first and see it fail for the right reason. A test that passes on its first run is not
  accepted.
- Keep state that must survive a restart in Postgres, in exactly one place.
- Raise on an unexpected condition. Fail fast.
- Read timeouts, names, URLs, paths, and thresholds from configuration. Each constant has exactly one source.
- Use a maintained library or a standard when one exists; name it in the change.
- Write the minimum code that satisfies the spec.
- Put every scenario that goes through the model engine into the engine conformance suite, so that CI runs it against
  every adapter (`A-13`).
- Update spec and code in the same change. A mismatch between `openspec/specs/` and the code is a defect.
- Write everything in English: code, comments, specs, docs, commit messages.
- Declare every bus message in `proto/` and send it through `internal/bus` (`A-16`).
- Pin every GitHub Action by commit hash and every container image by digest.

**Stop and report instead of deciding:**

- The spec does not say what to do, or two parts of it disagree.
- The work needs a mechanism the change does not name: timer, timeout, limit, retry, cache, queue, table, flag, filter,
  check.
- The work touches an open question `Q-*` in `docs/architecture.md`.
- The work needs a new dependency, a new process, or a new table that the change does not list.

**Never:**

- Write secrets, keys, tokens, personal data, real hostnames, IP addresses, or personal names into any file or commit
  message. Read the value from an environment variable and add the variable to `.env.example` with a placeholder.
- Add a mechanism the change does not name.
- Layer a guard, reconciliation, deduplication, or retry over a defect. Fix the place where the defect originates.
- Add a fallback path, a silent default, or a degraded mode.
- Use `sleep`, a polling loop, or an artificial pause in code, tests, or infrastructure. Use an event, a signal, or an
  injected fake clock. A timer that belongs to a tool or library is allowed only when the change's design lists it.
- Keep restart-surviving state in process memory, or store one fact in two places.
- Leave dead code, commented-out code, debug output, or `TODO` notes.
- Add a setup step beyond `docker compose up`, the two node install commands of `README.md`, one `.env` file, and
  the engine runtime's own installation and login on the node's machine.
- Edit files under `openspec/specs/` directly; they change only when a change is archived.
- Derive a requirement from an older codebase or from "common practice". Requirements come from the project owner.
- Write a test that names a specific engine adapter or is skipped for one.
- Depend on a specific model runtime outside its adapter (`A-11`).
- Run `git rebase` or force push.
