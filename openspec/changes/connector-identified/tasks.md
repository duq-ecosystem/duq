Each task of sections 1 to 5 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail
for the reason expected, then only the code that passes it and every earlier test is written. A scenario marked
"regression" may pass on its first run.

## 1. The identity and the secrets in the port

- [ ] 1.1 `Pipeline: The store of connectors keeps its contract in memory`, the cases of the identity: the suite does
  not compile (`Add` returns one value, `Remove` and `SetSignIn` take a name); D-1: `Connector.ID`, the port
  `connectors.Store`, the store in memory with its counter
- [ ] 1.2 `Pipeline: The store of tools keeps its contract in memory`, the cases of a removed connector whose name
  is kept again: the suite does not compile (the methods take a name); D-1: the port `connectors.ToolStore`
- [ ] 1.3 `Pipeline: The store of a connector's secrets keeps its contract in memory`: the suite does not compile
  (no `connectors.SecretStore`); D-2: the port, `connectors.Secrets`, the store in memory
- [ ] 1.4 `Pipeline: A renewal with no grant kept is not found`, the half of `connectorstest.Grants`: the test
  fails (the double panics); D-7
- [ ] 1.5 The manager compiles on the ports as they now are, every write given the connector that was read, with
  its behaviour unchanged: `Dependencies.Secrets` in place of `Keys`, the vault over `SecretStore`, `readSecret`,
  `writeSecret` and the import of `internal/secrets` gone; the tests of the manager stay green, their fixtures
  keeping a key and a grant through the store in memory

## 2. Postgres

- [ ] 2.1 `Pipeline: The store of connectors keeps its contract on Postgres`: the suite fails (no column `id`);
  D-1, D-2, D-3, D-4: `0006_connectors_identified.sql`, the statements of the adapter by `id`, `New` given the
  sealing, the strict list of `connectors/postgres` in `.golangci.yaml`, `cmd/duq/outside.go`
- [ ] 2.2 `Pipeline: A connector's key and grant are not stored readable`; regression after 2.1
- [ ] 2.3 `Pipeline: The migrations create the table secrets` and the test of the migrations in `test/integration`
  stay green with the sixth file

## 3. A write names the connector it was read as

- [ ] 3.1 `Pipeline: A key given while its connector is removed is kept nowhere`: the test fails (the key is kept
  under the name and the next connector of the name does not wait); D-2, D-5: `Key` writes by `SetKeys`, the one
  function that answers for a connector that is gone
- [ ] 3.2 `Pipeline: A key given while its connector is replaced reaches no server`; regression after 3.1, the test
  of F7
- [ ] 3.3 `Pipeline: A connection that ends after another address took its name connects nothing`: the test fails
  (both answer `is connected`, and the connector holds the tools of the first server); D-5: `keep` reads what
  `Add` returns; the parameter `kept` goes
- [ ] 3.4 `Pipeline: Two connections of one address both connect it`; regression after 3.3
- [ ] 3.5 `Pipeline: A refresh that ends after its connector was replaced leaves the other as it is`; regression
  after 1.5
- [ ] 3.6 `Pipeline: A call whose connector was replaced sends nothing`: the test fails (the first server is called
  with the key of the second); D-5: `call` reads the secrets of the listed connector and answers for one that is
  gone
- [ ] 3.7 `Pipeline: A sign-in removed before a call renews it is the call's failure`, as the delta words it, and
  `Pipeline: A renewal with no grant kept is not found`, the half of the manager's grants: the test fails (the
  text is `did not answer: its sign-in was removed`); D-7: `errSignedOut` goes
- [ ] 3.8 `unlessRemoved` has no call left and is deleted. `Pipeline: A connector removed during its refresh is told
  as not connected`, `Pipeline: A connector removed during its connection is told as not connected`,
  `Pipeline: A connector removed before its tools are set is told as not connected` and
  `Pipeline: A connector removed twice at once is removed` stay green, and so does
  `Pipeline: Forgetting a server removes its key and its grant`, as the delta words it

## 4. The removal and the list

- [ ] 4.1 `Pipeline: A removal that fails keeps no secret without its connector`, as the delta words it: the test
  fails (the keys and the grant are deleted before the row); D-1, D-2: the removal is `Store.Remove`,
  `vault.forget` and the two steps of `drop` go. The test of
  `Pipeline: A removal that fails after the secrets is finished by the next` goes with the path it held
- [ ] 4.2 `Pipeline: A renewal under way at a removal keeps no grant`, as the delta words it: the test fails (the
  removal waits for the renewal); D-7
- [ ] 4.3 `Pipeline: A removed connector keeps no token`, `Pipeline: Removing the connector deletes its sign-in`,
  `Pipeline: Removing deletes the server, its tools and its secret`; regression
- [ ] 4.4 `Pipeline: The connectors and their tools are listed by one read`: the test fails (the store is asked for
  the tools of each connector); D-6: `Store.List` with the tools, `Manager.tools` goes
- [ ] 4.5 `Pipeline: A connector removed while the lists are read is left out`, as the delta words it; regression
  after 4.4

## 5. The sign-in

- [ ] 5.1 `Pipeline: A sign-in that ends after its connector was replaced keeps nothing`: the test fails (the notice
  `Duq failed while signing in to`); D-8
- [ ] 5.2 `Pipeline: A sign-in whose name another address took gives no link`: the test fails (the link is kept on
  the other connector); D-8
- [ ] 5.3 `Pipeline: A sign-in whose connector was removed before its link answers its request`; regression
- [ ] 5.4 `Pipeline: A store that fails before a sign-in's link is the request's error`, as the delta words it, and
  the scenarios of `A sign-in that began is kept by the store of connectors`, `The store decides whose sign-in of a
  connector stands`, `A sign-in is kept as one secret`, `A store that fails in a sign-in is told as Duq's failure`
  and `A failure of Duq's own store is the core's failure` stay green

## 6. Checks

- [ ] 6.1 The comments of `catalogue.resolve` and `catalogue.free` say what they do (D-9); the strict list of
  `internal/connectors/manager` in `.golangci.yaml` loses `internal/secrets` and `internal/secrets/secretstest`
  (`Pipeline: The import rules of the connectors hold`)
- [ ] 6.2 `docs/architecture.md`: `A-10` and `A-24` say that a connector's keys are sealed in its row, behind the
  port `connectors`. `AGENTS.md`: the rows of `internal/connectors`, `internal/connectors/manager`,
  `internal/connectors/connectorstest`, `internal/connectors/postgres` and `internal/secrets`
- [ ] 6.3 `go build ./...`, the linter, `go test -short -race -count=1 ./...`,
  `go test -race -count=1 ./test/integration/...`, `govulncheck`, `openspec validate --all --strict`
- [ ] 6.4 The description of the pull request gives, for `internal/connectors`, `internal/connectors/manager`,
  `internal/connectors/postgres` and `internal/connectors/connectorstest`, the lines of working code and the
  linter's findings before and after
- [ ] 6.5 The checks of the pull request are green, and it is merged by rebase

## 7. Production

- [ ] 7.1 Before the deployment: production holds a server connected by a key and a server the owner signed in to
- [ ] 7.2 Deploy: the job `release` is green, and `GET /health` reports the commit
- [ ] 7.3 `The secrets of the connectors are moved into their rows`
- [ ] 7.4 `A server is connected, used and removed after the connectors were identified`
- [ ] 7.5 `A connection survives a restart`, `A sign-in survives a restart`, `A server with a key is connected`,
  `The store holds no readable token`, `The owner connects, uses and removes a server after the faults are closed`
  and `The owner uses and lists the connected servers as before`
- [ ] 7.6 Archive the change: `openspec-archive-change`, after `signin-kept`, `sign-in-return`, `audit-faults`,
  `connector-error-kinds` and `commands-apart`
