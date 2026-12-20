## Context

`.golangci.yaml` enables a narrow set of linters; `gocritic` runs one check; `gosec` G204, G304 and G702–G704 are
excluded for the whole repository. The audit's findings, each with its file, are the tasks of `tasks.md`; line
numbers there are those of the commit the audit read and locate the code, not bind it.

## Goals / Non-Goals

**Goals:** every finding fixed at its origin; the guidelines held by the pipeline from now on, so that a later
change cannot bring the defects back; less code than before: the non-test, non-generated Go code of the repository,
counted without blank and comment lines, is smaller after the change than before it, and the pull request states the
count of every package before and after.

**Non-Goals:** a new capability; `internal/connectors` (its own change); anything of D-3.

## Decisions

### D-1. The linters

Enabled in addition to today's: `revive` (its default rules and `exported`), `bodyclose`, `noctx`, `contextcheck`,
`containedctx`, `nilerr`, `nilnil`, `unparam`, `thelper`, `tparallel`, `paralleltest`, `copyloopvar`, `intrange`,
`usestdlibvars`, `perfsprint`, `sloglint`, `musttag`, `exhaustive`, `errname`, `rowserrcheck`, `sqlclosecheck`,
`misspell`, `unconvert`, `errorlint`, `wastedassign`, `prealloc`, `gochecknoglobals`, `gochecknoinits`; the
formatter `goimports`; `gocritic` with its default `diagnostic` and `style` checks. A linter of this list that the
pinned golangci-lint does not have is left out and named in the pull request. A rule a place must break is silenced
at that place by `//nolint:<linter>` with its reason, never for the repository; the sentences for the owner keep
their `staticcheck` marks. `depguard` gains the rule of the scenario of `test-pyramid`.

### D-2. What somebody observes differently

- **The text of a rejected tool.** `the model tried to use a tool; tools are not available yet.` becomes
  `the model tried to use a tool Duq did not offer.`, one constant `engine.ErrToolRejected` used by the three
  adapters.
- **Arguments that are not JSON.** The native adapter checks a tool call's arguments with `json.Valid`. For a
  call that fails it, the tool is not called, the model gets the tool message
  `invalid arguments for tool "<name>": not JSON`, and the part of the reply holds the arguments marshalled as a
  JSON string. The runtime adapters receive arguments through the MCP SDK, which refuses a malformed call itself.
- **A core failure inside a tool call.** `mcpbridge` keeps the first error `Provider.Call` returned during a step
  and gives the runtime a tool error for it; the adapter takes it after the runtime's reply (`Bridge.Err()`, reset
  by the next step's offer) and returns it from `Step`.
- **An unknown frame.** `link` returns an error from the stream's handler; `cmd/duq-node` returns one from its
  loop, and opens the stream again after its pause, as after any end of the stream.
- **`DUQ_TELEGRAM_POLL_GRACE`**, seconds, above zero, `10` in `deploy/.env.example`: how much longer than
  `DUQ_TELEGRAM_POLL_TIMEOUT` the core waits for Telegram's answer to a long poll.

### D-3. What is not done, and why

- `read_only` and resource limits of the services: what a runtime writes and how large the machine is are not known
  to the repository; `cap_drop` and `no-new-privileges` are.
- Enums for `type` and `role` in `proto/`: they carry the values of `internal/dialog`, whose one source is Go; an
  enum would be a second table of them.
- A UUID library: the hand-written version 4 is ten lines and adds no dependency.
- The package name `file` of `internal/credentials/file`: an adapter is named by what it stores in, like
  `postgres`.
- The service `edge` and the derived variables of `deploy/.env.example`: `client-interface` replaces both.
- `tools.ValidateSchema` stays in the port: the connectors apply it when they keep a tool and may not import an
  engine's package; `mcpbridge` proves by its test that its SDK takes what the rule takes.

### D-4. `internal/channel/channeltest`

The in-memory channel `Memory` (it implements `Channel`, `Drafts`, `Approvals`, `Choices`, records what it was
sent, and hands the test an inbound message) with the contract suite of the channel port, which the Telegram
adapter's unit tests also run through a `http.RoundTripper` of the test. The agent's tests use `Memory` instead of
their `plainChannel`, `approvalChannel`, `choiceChannel` and of the Telegram adapter.

### D-5. The services that read every pull request

The linters of D-1 hold what a rule can state. Two services, both free for a public repository and both ready-made,
hold the rest, so that no check is a program of this repository:

- **SonarQube Cloud**, started by the action `SonarSource/sonarqube-scan-action` pinned by commit hash, as the job
  `sonar` of `.github/workflows/ci.yaml`, with the token in the repository secret `SONAR_TOKEN` and the project in
  `sonar-project.properties` at the root (sources: the programs; `internal/gen` not read; tests counted as tests).
  The job runs the unit tests for their coverage (`go test -short -coverprofile`), with the adapters of Postgres,
  the migrations left out of the coverage, since the integration tests cover them. It waits for the
  quality gate `Sonar way` on new code (`sonar.qualitygate.wait`) and fails with it: no new issue, new code
  duplicated under 3 %, new code covered 80 %. The job is a required check of a pull request. It runs at a push to
  `master` and at a pull request of a branch of this repository; a pull request of a fork has no secret, and the
  job does not run for it. It is the bound on code growing by repetition; a count of lines written by this
  repository is not added.
- **CodeRabbit**, the GitHub application, with `.coderabbit.yaml` at the root: reviews in English, the profile
  `assertive`, its own run of `golangci-lint` with the repository's configuration, the instruction to report code
  that the change's spec delta does not ask for. Its review is read by the lead before a merge; it is advice, not a
  required check.

The owner signs in to both services with GitHub and installs their applications; nothing else is asked of him.

Measured on `master` at `fa811b7` with the linters of D-1, `dupl` and `goconst`: 471 issues, 62 in the code of the
programs and 409 in tests (153 tests that are not parallel, 180 repeated string literals, 31 helpers without
`t.Helper`); `dupl` reports nothing.

## Risks / Trade-offs

- A wide change can break behaviour unseen → small commits, the tests green after each; no test deleted without an
  equal test of the same scenario; after the deployment every scenario without `Pipeline:` of the capabilities the
  change touches is verified again on the production installation.
- Newly enabled linters may flag code that is right → a `//nolint` with its reason at that place; more than a
  handful for one linter means its configuration is wrong, and it is configured, not silenced.
- Removing the `Step` RPC breaks the wire of `proto/` → the core and the engine's service are one image and are
  deployed together; `buf breaking` is told of the removal by `reserved` names and numbers.

## Migration Plan

One pull request after `connector-hardening` and `core-structure`; `DUQ_TELEGRAM_POLL_GRACE=10` is added to the
production `.env` at the deployment. Rollback is the previous image.

## Open Questions

None.
