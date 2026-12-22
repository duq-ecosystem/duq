## 1. Faults

Each task is one scenario of the delta: its test first, seen to fail for the reason expected, then only the code
that makes it and every earlier test pass. The decision named is the one of `design.md`.

- [x] 1.1 `Pipeline: A connection that fails again ends the sign-in under way`; D-1: `drop` ends the sign-in, and
  `Remove` loses its own call of `forget`
- [x] 1.2 `Pipeline: A renewal under way at a removal keeps no grant`; D-1 and D-9: `vault.forget` takes the one
  place of renewal, which replaces the map of places by connector
- [x] 1.3 `Pipeline: A renewal is given the grant kept last and keeps what it returns`, as the delta restates it;
  D-9: `Renew` loses the comparison, and `countedPut` is deleted
- [x] 1.4 `Pipeline: The core's stop waits for a sign-in under way` of `architecture`; D-2: `SignIns.Close`, and
  its call in `cmd/duq/core.go`
- [x] 1.5 `Pipeline: A renewal the store fails is the call's error`, against the client of the servers; D-3: the
  promise of the port (a regression test: it may pass at once)
- [x] 1.6 `Pipeline: A store that fails while a call renews its token is the call's error`; D-3: the mark in
  `readSecret` and `writeSecret`, `apart`, its call in `call`; the server in memory renews its grant at a request
- [x] 1.7 `Pipeline: A store that fails while the tools are read keeps the connector`; D-3: `apart` in
  `definitions`
- [x] 1.8 `Pipeline: A store that fails while a failed connection is undone is the request's error`; D-3: the
  error of a sign-in without a link is the error of `begin`
- [x] 1.9 `Pipeline: A store that fails before a sign-in's link is the request's error`; D-3: `signedIn` returns
  the server's failure apart from the core's error
- [x] 1.10 `Pipeline: A store that fails at the end of a sign-in keeps the connector and its grant`; D-3: `told`
  tells the owner Duq's failure and undoes nothing
- [x] 1.11 `Pipeline: A sign-in that ends well is told as the connection whatever its start took`; D-5: one timer,
  the end outside the bounds, `errLate` deleted; `Pipeline: A server that stalls its sign-in is told in time` and
  `Pipeline: A sign-in nobody finished is told` stay green
- [x] 1.12 `Pipeline: A sign-in stopped before its link answers the request that began it`; D-5
- [x] 1.13 `Pipeline: An SSE server that names an endpoint at another origin is not followed`, then
  `Pipeline: An SSE server that names an endpoint of its own origin is sent the key` (a regression test); D-4
- [x] 1.14 `Pipeline: A found tool called by its own name with arguments that do not fit calls nothing`, then
  `Pipeline: A found tool called by its own name with arguments that fit runs`; D-6

## 2. Removals

Each task removes code; the tests named stay green, and no new behaviour is added.

- [x] 2.1 D-7: the registry is asked by `catalogue.search`; `needsKey` is deleted; the tests of the search stay
  green
- [x] 2.2 D-8: one pass replaces `compare` and `keepStates`;
  `Pipeline: A refresh keeps the state of an unchanged tool by the manager's rule` and
  `Pipeline: A refresh keeps what did not change and asks for what did` stay green
- [x] 2.3 D-10: `registry.Limit` is deleted, and the core reads the limit as `environment.Positive`;
  `Pipeline: A wrong variable of the catalogue stops the core` loses its case of 101 in `cmd/duq/main_test.go`
- [x] 2.4 D-10 and D-15: the contract of the stores first — the case of `SetState` for an absent tool is reduced
  to the absent connector, and the case of a state set during a replacement becomes the two cases without a
  goroutine — then the count is deleted from `SetState` of the store in memory and of `postgres.go`
- [x] 2.5 D-11: `cmd/duq/featured.go` becomes the literal; `featured.json`, `featured_test.go`, `unshippable`, the
  loop and the error of `manager.New` and `TestAShippedServerDuqCannotConnectStopsTheManager` are deleted; the
  callers of `New` in `cmd/duq/core.go` and `test/integration/connectors_test.go` follow
- [x] 2.6 D-12: `connection` has two branches; `TestAnUnknownTransportIsAnError` is deleted
- [x] 2.7 D-14: the migration that drops `connectors.created_at`;
  `Pipeline: The store of connectors keeps its contract on Postgres` and the test of the migrations stay green
- [x] 2.8 D-15: `internal/secrets/secrets_test.go` is deleted
- [x] 2.9 D-16: `connectorstest.ServersContract`, run against the servers in memory and the client of the
  servers (`Pipeline: The servers in memory and the client of the servers keep one contract`); the tests of the
  client it now shows are deleted
- [x] 2.10 D-16: `connectorstest.RegistryContract`, run against the registry in memory and the client of the
  registry (`Pipeline: The registry in memory and the client of the registry keep one contract`); the tests of
  the client it now shows are deleted

## 3. Documents and checks

- [x] 3.1 `AGENTS.md`: the row of `cmd/duq` names `featured.go` as the shipped list and no `featured.json`; the
  row of `internal/connectors/manager` no longer says that `New` refuses a shipped server; the row of
  `internal/connectors/connectorstest` names the contracts of the servers and of the registry
- [ ] 3.2 Build, linter, `go test -short -race -count=1 ./...`, the integration tests, govulncheck,
  `openspec validate --all --strict`; the count of working lines and of the linter's violations before and
  after, for the pull request

## 4. Production and the archive

- [ ] 4.1 Deploy, and see in the core's log that the migration ran and the core started
- [ ] 4.2 Verify on the production installation every scenario of the five deltas whose title does not start with
  `Pipeline:`: `The owner connects, uses and removes a server after the faults are closed`,
  `The shipped servers are offered after the list became code`, `A connection survives a restart`,
  `A node connects after the names moved`
- [ ] 4.3 Archive the change: `openspec-archive-change`, after `structure-connectors` is archived
