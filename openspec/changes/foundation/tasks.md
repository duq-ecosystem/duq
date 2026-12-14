# Tasks

Every task that names scenarios is done by TDD (`AGENTS.md`): the failing tests of the named scenarios first, each
named `Test` plus the scenario title in CamelCase; then the minimum code that makes them pass. After every task
`go tool -modfile=tools/deps/go.mod golangci-lint run` exits 0 and the tests written so far pass.

## 1. Documents and scaffolding

- [ ] 1.1 Apply the updates of design D-14 to `AGENTS.md` and `docs/architecture.md`; verify
  `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict` exits 0.
- [ ] 1.2 Scaffolding: Go 1.27.5 on the development machine; `go.mod` (module `github.com/duq-ecosystem/duq`,
  `go 1.27.5`); `tools/deps/go.mod` and `tools/gitleaks/go.mod` (design D-11); `.gitignore`, `.dockerignore`,
  `.env.example` (design D-6); `.golangci.yml` (design D-12). Verify the four tools run through `go tool -modfile`
  and `golangci-lint config verify` exits 0.
- [ ] 1.3 Compose base — spec "Stack starts with one command", scenario "Stack refuses a missing variable": the test
  in `test/compose` (design D-10); then `compose.yaml` with the `postgres` and `nats` services (design D-6).
- [ ] 1.4 Message contract — spec "The message contract is checked by tools": `proto/duq/node/v1/info.proto`,
  `buf.yaml`, `buf.gen.yaml`, the `tool` directive for `protoc-gen-go`, the generated code in `internal/gen` (design
  D-5). Verify `buf lint` exits 0, and that `rm -r internal/gen` followed by `buf generate` leaves
  `git status --porcelain` empty.

## 2. Core

- [ ] 2.1 Harness and entry points — spec "Programs carry their build revision" (2 scenarios), "Unknown command-line
  arguments are rejected" (scenarios "Unknown core subcommand", "Unknown node subcommand"): the harness of design
  D-10 and the four tests; then `internal/version`, `cmd/duq/main.go`, `cmd/duq-node/main.go` in the intermediate
  state of design D-4.
- [ ] 2.2 Configuration — spec "Core reads its configuration from the environment" (4 scenarios): the configuration
  (design D-3), the bus connect function (design D-4), the start order up to `net.Listen`.
- [ ] 2.3 Server — spec "Core announces readiness" (1 scenario), "Core reports health" (3), "Every HTTP request has
  an identifier" (1), "Processes stop on a termination signal" (scenario "Core stops on SIGTERM"): the HTTP server,
  the outermost handler of design D-5, the health handler, the stop order of design D-4.
- [ ] 2.4 `duq healthcheck` — spec "Core checks itself from the command line" (3 scenarios), "Unknown command-line
  arguments are rejected" (scenario "Extra argument after healthcheck").

## 3. Node

- [ ] 3.1 Configuration — spec "Node reads its configuration from the environment" (2 scenarios): the configuration,
  the bus connect call, `NodeNamePattern` in `internal/bus` (design D-5).
- [ ] 3.2 Information responder — spec "Node answers information requests" (1 scenario), "Bus messages follow one
  contract" (2), "Processes stay up while the bus is unreachable" (1), "Processes stop on a termination signal"
  (scenario "Node stops on SIGTERM"): `Decode`, `Respond`, `RespondError`, the subscription, the event loop (design
  D-4, D-5).
- [ ] 3.3 Readiness notification — spec "Node reports readiness to the service manager" (2 scenarios): the datagram
  (design D-8).
- [ ] 3.4 Node lookup — spec "Core looks up a node over the bus" (3 scenarios), "Node lookup reports failures" (3):
  `bus.Request`, `RemoteError`, `DecodeError`, the handler (design D-5).
- [ ] 3.5 Installer — spec "Node installs itself as a host service" (1 scenario), "Node install fails loudly" (7):
  the fake `systemctl` of design D-8 and the eight tests; then `duq-node install`.

## 4. Stack

- [ ] 4.1 Image and full stack — spec "Stack starts with one command" (scenario "Stack starts from the example
  configuration"), "Container logs are bounded" (1 scenario): the two tests in `test/compose` (design D-10); then
  `Dockerfile` (design D-7) and the `duq` service with the volumes, healthchecks, restart policy, and log limits in
  `compose.yaml` (design D-6). Verify `docker build .` without the `REVISION` argument fails.

## 5. Documents

- [ ] 5.1 `README.md` (design D-14). Verify every command of the `Commands` section of `AGENTS.md` except the last
  runs as written on the development machine and exits 0, and the coverage commands of design D-11 report at least
  80 percent.

## 6. Pipeline and production

- [ ] 6.1 `.github/workflows/ci.yaml` with job `check` (design D-11), and push to `master`. Verify on GitHub that the
  run is green and its log shows every check. This run executes the scenarios "Pipeline: passing push is green",
  "Pipeline: repository passes the linter", "Pipeline: generated code is current", "Pipeline: contract passes lint
  and compatibility", "Pipeline: no reachable vulnerability", "Pipeline: coverage is at least the minimum".
- [ ] 6.2 Repository settings of design D-11 and deployment access of design D-15: the key pair, the public key in
  root's `authorized_keys` on the server with the option `restrict`, the four secrets in the environment
  `production`; delete the local copy of the private key.
- [ ] 6.3 Make the `duq` container package public. Verify `docker pull ghcr.io/duq-ecosystem/duq:<hash>` succeeds
  without credentials (scenario "Pipeline: push to master publishes the image").
- [ ] 6.4 Prepare the server as root: clone the repository to the deployment path, create `.env`, run the quick
  start of `README.md` exactly as written, including the two node commands. Verify `GET /health` and
  `GET /nodes/<name>` return 200 and `systemctl is-enabled duq-node` prints `enabled`.
- [ ] 6.5 Add job `deploy` to the workflow (design D-15) and push. Verify the job is green and both endpoints on the
  server report the pushed commit hash as `version` (scenario "Pipeline: green push is deployed").

## Workflow follow-up

- Verify the change against the spec with `openspec-verify-change`.
- Archive the change; set the status of `foundation` in `docs/capabilities.md` to `done`.
