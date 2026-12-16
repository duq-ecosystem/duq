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
| `.agents/skills/`, `.claude/skills/` | OpenSpec skills, generated and not tracked: `openspec-propose`, `openspec-apply-change`, `openspec-verify-change`, `openspec-archive-change` | To run a workflow step |
| `install.sh` | The install command of `README.md`: checks root and Docker, takes `duq` out of the image, runs `duq install` | Changing how a machine is set up |
| `embed.go` | The root package `duq`: `compose.yaml` and `.env.example` embedded, for the installer, and `models.json` | Changing what an installation holds |
| `models.json` | The table of models (`A-22`): the model of every engine adapter for the levels `default`, `cheap` and `strong`; the only place that names a model | Changing a model or adding an engine adapter |
| `internal/models` | The reader of `models.json`: `Parse`, `Table.Model`, the levels | Changing the form of the table |
| `cmd/duq` | The core and its composition root: `duq` (run), `duq healthcheck`, `duq login` and `duq install`; configuration, HTTP server, handlers | Working on the core |
| `cmd/duq-node` | The node and its composition root: `duq-node` (run) and `duq-node install`; configuration, information responder, readiness notification, installer | Working on the node |
| `internal/version` | `var Revision string`, set at build time | Never edited |
| `internal/dialog` | Values of a conversation: `Message`, `Part`, `Role`, `Usage` | Changing the form of a message |
| `internal/engine` | The engine port (`A-11`): `Engine`, `Request`, `Reply`, `Config`, `Adapter`, `Setup`, `Credentials`, `Prompt`, `ErrSignedOut` | Changing what every engine adapter offers |
| `internal/engine/antigravity` | The Antigravity CLI adapter | Changing how the core talks to the Antigravity CLI |
| `internal/engine/claude` | The Claude Code CLI adapter: one kept `claude -p` process spoken to in stream-json; the subscription token of `claude setup-token` as its sign-in | Changing how the core talks to the Claude Code CLI |
| `internal/engine/native` | The native engine adapter: one chat completion call per step to the model provider; the API key as its sign-in | Changing how the core talks to a model provider |
| `internal/engine/registry` | The engine adapters by name | Adding an engine adapter |
| `internal/channel` | The channel port: `Channel` (with the owner's address), `Inbound` | Changing what every channel adapter offers |
| `internal/channel/telegram` | The Telegram adapter: polling, sending, splitting of long answers; the bot's name and its first sender for the installer | Changing how the core talks to Telegram |
| `internal/credentials/postgres` | What a sign-in hands to Duq, in the table `credentials` | Changing the table `credentials` |
| `internal/journal` | The journal port: `Journal`, `Event`, `ErrDuplicate` | Changing how facts of the conversation are kept |
| `internal/journal/postgres` | The journal in the table `events` | Changing the table `events` |
| `internal/inbox` | The inbox port: `Inbox`, `Input`, `ErrInvalid` | Changing what starts a turn |
| `internal/inbox/jetstream` | The inbox in the stream `DUQ_INBOX` | Changing the stream or its consumer |
| `internal/memory`, `internal/tools`, `internal/tasks` | Ports declared without an adapter | Starting their capabilities |
| `internal/agent` | The application: the turn loop, the event types, the context assembly and its compaction, the system text and the summarising instruction, the greeting | Changing how an input becomes an answer |
| `internal/install` | `duq install`: the configuration, the questions, the runtime's installation, the sign-in, the start of the stack and the node | Changing what the installer does |
| `internal/bus` | Bus connection, subjects, headers, request and reply helpers | Sending or receiving a bus message |
| `internal/gen` | Go code generated from `proto/` | Never edited by hand |
| `internal/migrations` | Embedded goose SQL migrations of the core's database, applied at start | Adding or changing a table |
| `proto/` | Protobuf message declarations | Adding or changing a bus message |
| `tools/deps/go.mod`, `tools/gitleaks/go.mod` | Separate modules that pin the versions of the development tools | Updating a tool |
| `test/e2e` | Black-box tests of the built programs | Writing a scenario test |
| `test/conformance` | The engine and channel conformance suites (`A-13`), run against every adapter | Writing an engine or channel scenario test |
| `test/spec` | The check that every scenario of the specs has a test of its name | Changing how scenarios are tied to tests |
| `test/doubles/telegram`, `test/doubles/antigravity`, `test/doubles/systemctl`, `test/doubles/docker`, `test/doubles/curl` | The Telegram double, the Antigravity CLI double, the systemctl double, and the Docker and curl doubles of the installer; `testdata` holds a recorded real session | Writing a test that talks to Telegram, to an engine, to systemctl, to Docker or to curl |
| `test/doubles/claude` | The double of the Claude Code CLI; `testdata` holds recorded real exchanges and their README | Writing a test that talks to the Claude Code CLI |
| `test/doubles/chatapi` | The double of a model provider's chat completion API, written from the provider's documentation | Writing a test that talks to a model provider |
| `test/compose` | Tests of the image and of the stack started by `docker compose` | Changing `compose.yaml` or `Dockerfile` |
| `test/install` | The pipeline's run of `install.sh` as root, under the build tag `install`; never run on a developer's machine | Changing `install.sh` or the installer |
| `deploy/deploy.sh` | The deployment commands the production server runs | Changing how a push reaches production |

## Commands

```
npx --yes @fission-ai/openspec@2.4.1 init --tools antigravity,claude    # create the skills under .agents/ and .claude/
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
- Put every scenario of an engine or channel adapter into the conformance suite of its port, so that CI runs it
  against every adapter (`A-13`).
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
- Add a setup step beyond the install command of `README.md` and the questions it asks.
- Edit files under `openspec/specs/` directly; they change only when a change is archived.
- Derive a requirement from an older codebase or from "common practice". Requirements come from the project owner.
- Write a test that names a specific adapter or is skipped for one.
- Depend on a specific model runtime outside its adapter (`A-11`).
- Run `git rebase` or force push.
