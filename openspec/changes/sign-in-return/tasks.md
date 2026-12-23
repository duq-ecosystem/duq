Every task that names a scenario is one cycle of TDD: the scenario is turned into one test, the test is seen to fail
for the reason expected, and only then the code is written. A task that only deletes names the tests that held the
deleted code and is done when every test passes without it. The mechanisms are those of `design.md`; nothing else is
added.

## 1. The type of an address (`internal/environment`)

- [x] 1.1 `environment.Origin`: a unit test that reads `https://duq.example` and refuses `https://duq.example/x`,
      `http://duq.example` and `duq.example`, each error naming the variable (the empty value is refused by
      `notEmpty`); then the type, with the rule of `publicaddress.Valid` moved (design D-5). Done when the test
      passes; `AGENTS.md`'s row of `internal/environment` names `Origin`.

## 2. The core's client of the hub (`internal/connectors`, `internal/connectors/hub`)

- [x] 2.1 `connectors.Return` and `connectors.ErrReturn` (D-4). `Pipeline: The client asks the hub's outcome with
      the state`, `Pipeline: The client takes the outcome once the hub holds the wait`,
      `Pipeline: A wait ended by its context returns the context's error` and
      `Pipeline: An outcome longer than the bound is a failure of the return`: unit tests of `hub.Client` with a
      `http.RoundTripper` of the test whose body is an `io.Pipe`; then `hub.Client.Await` (D-2).
- [x] 2.2 The strict depguard rule of `internal/connectors/hub` (the standard library and `internal/connectors`),
      `cmd/duq` allowed to import it, and its exclusion from the rule `unnamed`.

## 3. The manager takes the outcome through the return

- [x] 3.1 `connectorstest.Return`, the return in memory (D-4); the manager's tests move from `SignIns.Authorize` and
      `SignIns.Refuse` to it, and every test of `signin_test.go` and `manager_test.go` passes.
- [x] 3.2 `Pipeline: The link waits for the hub`, `Pipeline: The outcome of the hub ends the sign-in`,
      `Pipeline: The callback finishes the connection`, `Pipeline: A refusal of the service is told`,
      `Pipeline: A sign-in nobody finished is told`: unit tests of the manager over the return in memory; then
      `Dependencies.Return`, the fetch through `Await`, `SignIns` without `states`, `callback`, `take`, `Authorize`,
      `Refuse` (D-4).
- [x] 3.3 `Pipeline: A hub that refuses the wait fails the request` and
      `Pipeline: A wait cut after the link is Duq's failure`: unit tests with a return in memory that fails with
      `ErrReturn`; then `apart` with `connectors.ErrReturn` (D-4).
- [x] 3.4 `Pipeline: A removed connector ends its wait`: a unit test over the return in memory; it passes on the
      code of 3.2.
- [x] 3.5 `Config.HubURL` and `ClientDocument(hubURL)`: `Pipeline: The link carries what the specification asks`,
      `Pipeline: A server without a Client ID Metadata Document registers Duq` and
      `Pipeline: The kept sign-in goes with every call` with `https://duq.example`. Delete `Manager.unauthorized`'s
      branch, its text and its test (`Pipeline: An installation without a public address says what it needs`).
- [x] 3.6 `AGENTS.md`: the rows of `internal/connectors` (`Return`), `internal/connectors/manager`,
      `internal/connectors/connectorstest`, a new row of `internal/connectors/hub`.

## 4. The core without a public listener (`cmd/duq`, `internal/api`)

- [x] 4.1 `Pipeline: A wrong variable of the sign-in stops the core`: the table of `cmd/duq/main_test.go` with
      `DUQ_HUB_URL` missing, `https://duq.example/x` and `http://duq.example`; then `DUQ_HUB_URL` in
      `ConnectorsConfig`, `hub.NewClient` given to the manager over the connectors' transport. The core's test
      environment drops `DUQ_PUBLIC_*` and holds `DUQ_HUB_URL=https://duq.example`.
- [x] 4.2 Delete `PublicConfig`, `publicURL`, `server.publicURL`, `addresses.public` and the third listener of
      `listen`; `Pipeline: The core has no route of a sign-in` as a unit test of `api.Core`. Delete
      `internal/api/public.go` and its tests; `internal/api` loses `internal/connectors` in `.golangci.yaml`; the
      reason of `G112` in `core.go` names the loopback port only.
- [x] 4.3 Delete `internal/publicaddress` and its rule in `.golangci.yaml`; `Pipeline: The core imports nothing of
      the installer` holds by the linter. `AGENTS.md`: the rows of `internal/api`, `cmd/duq`, and no row of
      `internal/publicaddress`.

## 5. The installer and the stack (`internal/install`, `deploy`)

- [x] 5.1 `Pipeline: The installer asks the questions of the first versions`: a unit test of `Run` on the plain
      screen in memory; then delete `public.go`, `public_test.go`, the question in `install.go`, `keyPublicURL`,
      `keyPublicHost`, `keyPublicEdge`, `keyPublicPort` and the check of `true`/`false` in `config.go`,
      `placement.profiles`, and the comment of `engine.go`. The test of `A configuration that fails a check
      replaces neither file` checks the `DUQ_ENGINE` its scenario names.
- [x] 5.2 `Pipeline: The variables of the public address leave .env`: a unit test of `Run` over the stack in memory;
      then `up -d --wait --remove-orphans` in `engine.go` (D-7). `switch_test.go` drops its cases of `edge`.
- [x] 5.3 Delete `Dialogue.Tell` and `Plain.Tell`, `Styled.Tell`;
      `Pipeline: A question whose check fails ends with its check's error`,
      `Pipeline: The installer writes nothing past its screen` and `Pipeline: Plain questions are lines` pass.
- [x] 5.4 `deploy/compose.yaml`: no `edge`, no network `edge`, no volume `edge-data`, no public port and no
      `DUQ_PUBLIC_*` of the core, `DUQ_HUB_URL: ${DUQ_HUB_URL:?}`; `deploy/.env.example`: `DUQ_HUB_URL` set to the
      product's site with its comment (D-5), no `DUQ_PUBLIC_*`, the comment of `COMPOSE_PROFILES` without `edge`.
      `test/compose` and `test/integration/core_test.go` drop `DUQ_PUBLIC_*`; `Stack starts from the example
      configuration`'s pipeline counterpart in `test/compose` passes with two published ports.
- [x] 5.5 `README.md`: the list of questions without the address, the upgrade line asks nothing, one sentence that
      a sign-in to an MCP server returns through the project's hub and needs no address of the machine. `AGENTS.md`:
      the rows of `deploy/compose.yaml`, `internal/install`, `internal/install/screen`. `docs/architecture.md`: the
      hub as an outside system the core calls over HTTPS, as Telegram; the Connections paragraph without the public
      listener and `edge` (the core to the hub, the browser and the authorization servers to the hub); `A-2`
      without `internal/publicaddress` and with `internal/connectors/hub` (proposal, decision f). Verified by
      reading each against the deltas.

## 6. Checks and production

- [x] 6.1 `go build ./...`, `go tool -modfile=tools/deps/go.mod golangci-lint run`, `govulncheck`, `gitleaks`,
      `go test -short -race -count=1 ./...`, `go test -race -count=1 -v ./...`,
      `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict`; `grep -rn DUQ_PUBLIC` over the repository
      outside `openspec/` finds only the test of `The variables of the public address leave .env`.
- [x] 6.2 The hub runs at the product's site from its own repository (design, Migration Plan), and
      `https://<the site>/oauth/client.json` answers from another machine: answered 200 on 23.12.
- [x] 6.3 Merge by a pull request with its checks green; the pipeline deploys production. On production:
      `The owner signs in to a server from the chat`, `A tool of a signed-in server answers`,
      `A sign-in survives a restart`, `An installation runs the copies`.
- [x] 6.3.1 `Stack starts from the example configuration`, the two published ports and no other
- [x] 6.3.2 Of 6.3, seen on production on 23.12: `An upgrade removes the edge of an installation that ran it`; `The
  owner uses the servers connected through the hub as before`, a tool switched off and on again, on a server without a
  sign-in; `The installer installs as before without an address`, but for the clean machine, as the task 6.4 below

The task 6.4 (an installation on a machine without a public address) is removed, not done by the
owner's decision: no installation on a separate machine.

## Workflow follow-up

- Archive after `connector-faults`, `connector-outcome`, `pipeline-trust` and `ports-true`, once the owner accepts the change on
  production.
