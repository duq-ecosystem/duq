Every task that names a scenario is one cycle of TDD: the scenario is turned into one test, the test is seen to fail
for the reason expected, and only then the code is written. A task that only deletes names the tests that held the
deleted code and is done when every test passes without it. The mechanisms are those of `design.md`; nothing else is
added.

## 1. The type of an address (`internal/environment`)

- [ ] 1.1 `environment.Origin`: a unit test that reads `https://duq.example` and refuses `https://duq.example/x`,
      `http://duq.example`, `duq.example` and the empty value, each error naming the variable; then the type, with the
      rule of `publicaddress.Valid` moved (design D-7). Done when the test passes; `AGENTS.md`'s row of
      `internal/environment` names `Origin`.

## 2. The hub (`internal/hub`, `cmd/duq-hub`)

- [ ] 2.1 `Pipeline: The hub's document names the client`, `Pipeline: The hub's addresses come from its configuration`
      and `Pipeline: The hub serves nothing else`: unit tests of
      `hub.New` with `httptest.NewRecorder`; then the handler, the route of the document (D-2), and the strict
      depguard rules of `internal/hub` and `cmd/duq-hub` (`Pipeline: The import rules of the hub hold`).
- [ ] 2.2 `Pipeline: A wait receives what the authorization server sent`,
      `Pipeline: A wait receives the service's error as it was sent` and `Pipeline: A state is handed over once`: unit
      tests in `testing/synctest` that serve the wait in a goroutine with a recorder, wait with `synctest.Wait` until
      it is blocked, then call the callback; then the waits keyed by SHA-256, the flushed headers, the object (D-3,
      D-5).
- [ ] 2.3 `Pipeline: A wait without a state is refused`, `Pipeline: A wait whose request ended is forgotten`,
      `Pipeline: A second wait for a state is refused`, `Pipeline: A wait beyond the bound is refused`: unit tests as
      in 2.2; then 400, the forgetting at the end of the request's context, 409, 503 (D-3).
- [ ] 2.4 `Pipeline: The callback answers the browser by what it was sent`: a unit test of the three pages and their
      headers; the texts move from `internal/api` (D-2).
- [ ] 2.5 `Pipeline: The hub's log holds no code and no state`: a unit test with a `slog` logger to a buffer.
- [ ] 2.6 `cmd/duq-hub`: `Pipeline: A wrong variable stops the hub`, `Pipeline: The hub refuses an argument` and
      `Pipeline: A slow request's headers are cut` as unit tests of its `run` function, which takes the lookup, the
      listen function, the output and the context (D-1, D-7); then `run` and `main`, with `http.Server.Close` at the
      end of the context.

## 3. The core takes the outcome from the hub (`internal/connectors`, `internal/hub`, the manager)

- [ ] 3.1 `connectors.Return` and `connectors.ErrReturn` (D-6). `Pipeline: A wait ended by its context returns the
      context's error` and `Pipeline: An outcome longer than the bound is a failure of the return`: unit tests of
      `hub.Client` with a `http.RoundTripper` of the test whose body is an `io.Pipe`; then `hub.Client.Await` (D-3).
- [ ] 3.2 `connectorstest.Return`, the return in memory (D-6); the manager's tests move from `SignIns.Authorize` and
      `SignIns.Refuse` to it, and every test of `signin_test.go` and `manager_test.go` passes.
- [ ] 3.3 `Pipeline: The link waits for the hub`, `Pipeline: The outcome of the hub ends the sign-in`,
      `Pipeline: The callback finishes the connection`, `Pipeline: A refusal of the service is told`,
      `Pipeline: A sign-in nobody finished is told`: unit tests of the manager over the return in memory; then
      `Dependencies.Return`, the fetch through `Await`, `SignIns` without `states`, `callback`, `take`, `Authorize`,
      `Refuse` (D-6).
- [ ] 3.4 `Pipeline: A hub that refuses the wait fails the request` and
      `Pipeline: A wait cut after the link is Duq's failure`: unit tests with a return in memory that fails with
      `ErrReturn`; then `apart` with `connectors.ErrReturn` (D-6).
- [ ] 3.5 `Pipeline: A removed connector ends its wait`: a unit test over the return in memory; it passes on the
      code of 3.3 or is the reason of the change it needs, nothing else.
- [ ] 3.6 `Config.HubURL` and `ClientDocument(hubURL)`: `Pipeline: The link carries what the specification asks`,
      `Pipeline: A server without a Client ID Metadata Document registers Duq` and
      `Pipeline: The kept sign-in goes with every call` with `https://duq.example`. Delete `Manager.unauthorized`'s
      branch, its text and its test (`Pipeline: An installation without a public address says what it needs`).
- [ ] 3.7 `AGENTS.md`: the rows of `internal/connectors` (`Return`), `internal/connectors/manager`,
      `internal/connectors/connectorstest`, new rows of `internal/hub` and `cmd/duq-hub`.

## 4. The core without a public listener (`cmd/duq`, `internal/api`)

- [ ] 4.1 `Pipeline: A wrong variable of the sign-in stops the core`: the table of `cmd/duq/main_test.go` with
      `DUQ_HUB_URL` missing, `https://duq.example/x` and `http://duq.example`; then `DUQ_HUB_URL` in
      `ConnectorsConfig`, `hub.NewClient` given to the manager. The core's test environment drops `DUQ_PUBLIC_*`
      and holds `DUQ_HUB_URL=https://duq.example`.
- [ ] 4.2 Delete `PublicConfig`, `publicURL`, `server.publicURL`, `addresses.public` and the third listener of
      `listen`; `Pipeline: The core has no route of a sign-in` as a unit test of `api.Core`. Delete
      `internal/api/public.go` and its tests; `internal/api` loses `internal/connectors` in `.golangci.yaml`; the
      reason of `G112` in `core.go` names the two loopback ports only.
- [ ] 4.3 Delete `internal/publicaddress` and its rule in `.golangci.yaml`; `Pipeline: The core imports nothing of
      the installer` holds by the linter. `AGENTS.md`: the rows of `internal/api`, `cmd/duq`, and no row of
      `internal/publicaddress`.

## 5. The installer and the stack (`internal/install`, `deploy`, `Dockerfile`)

- [ ] 5.1 `Pipeline: The installer asks the questions of the first versions`: a unit test of `Run` on the plain
      screen in memory; then delete `public.go`, `public_test.go`, the question in `install.go`, `keyPublicURL`,
      `keyPublicHost`, `keyPublicEdge`, `keyPublicPort` and the check of `true`/`false` in `config.go`, the argument
      of `placement.profiles`, and the comment of `engine.go`.
- [ ] 5.2 `Pipeline: The variables of the public address leave .env`: a unit test of `Run` over the stack in memory;
      then `up -d --wait --remove-orphans` in `engine.go` (D-10). `switch_test.go` drops its cases of `edge`.
- [ ] 5.3 Delete `Dialogue.Tell` and `Plain.Tell`, `Styled.Tell` with their tests;
      `Pipeline: A question whose check fails ends with its check's error`,
      `Pipeline: The installer writes nothing past its screen` and `Pipeline: Plain questions are lines` pass.
- [ ] 5.4 `deploy/compose.yaml`: no `edge`, no network `edge`, no volume `edge-data`, no public port and no
      `DUQ_PUBLIC_*` of the core, `DUQ_HUB_URL: ${DUQ_HUB_URL:?}`; `deploy/.env.example`: `DUQ_HUB_URL` set to the product's site with its
      comment (D-7), no `DUQ_PUBLIC_*`, the comment of `COMPOSE_PROFILES` without `edge`. `test/compose` and
      `test/integration/core_test.go` drop `DUQ_PUBLIC_*`; `Stack starts from the example configuration`'s
      pipeline counterpart in `test/compose` passes with two published ports.
- [ ] 5.5 `Dockerfile` builds and copies `duq-hub` (D-1); `deploy/hub/compose.yaml` (the service `hub` alone),
      `deploy/hub/.env.example` and `deploy/hub/README.md` (D-7, D-9). `Pipeline: The image runs the hub` and `Pipeline: A stopped hub ends the waits under way` in
      `test/compose`, on the image of the commit.
- [ ] 5.6 `README.md`: the list of questions without the address, the upgrade line asks nothing, one sentence that
      a sign-in to an MCP server returns through the project's hub and needs no address of the machine. `AGENTS.md`:
      the rows of `deploy/compose.yaml`, `Dockerfile`, `internal/install`, `internal/install/screen`, a row of
      `deploy/hub/`. `docs/architecture.md`: `P-6` the hub, the Connections paragraph without the public listener
      and `edge` (P-1 to the hub over HTTPS, the browser and the authorization servers to the hub), `A-2` without
      `internal/publicaddress` and with `internal/hub`, `A-9` naming the hub's stack (proposal, decision f).
      Verified by reading each against the deltas.

## 6. Checks and production

- [ ] 6.1 `go build ./...`, `go tool -modfile=tools/deps/go.mod golangci-lint run`, `govulncheck`, `gitleaks`,
      `go test -short -race -count=1 ./...`, `go test -race -count=1 -v ./...`,
      `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict`; `grep -rn DUQ_PUBLIC` over the repository
      outside `openspec/` finds nothing.
- [ ] 6.2 The operator starts the hub's stack on the site's machine behind its web server (design, Migration Plan)
      and verifies
      `The hub's document is reached from the internet`.
- [ ] 6.3 Merge by a pull request with its checks green; the pipeline deploys production. Verify on production:
      `An upgrade removes the edge of an installation that ran it`, `The owner signs in to a server from the chat`,
      `The owner's browser shows the hub's page after a sign-in`, `A tool of a signed-in server answers`,
      `A sign-in survives a restart`, `The owner uses the servers connected through the hub as before`,
      `Stack starts from the example configuration`, `An installation runs the copies`,
      `The installer installs as before without an address`.
- [ ] 6.4 On a machine without a public address (behind a router that forwards no port): verify
      `The owner installs Duq on a machine without a public address` and
      `An installation the internet cannot reach signs in to a server`.

## Workflow follow-up

- Archive after `connector-faults`, `connector-outcome` and `pipeline-trust`, once the owner accepts the change on
  production.
