## 1. The store keeps that a sign-in began

- [x] 1.1 `connectorstest.Contract`: the cases of `The port connectors.Store` and `The port connectors.ToolStore`
  (scenarios "Pipeline: The store of connectors keeps its contract in memory", "Pipeline: The store of tools keeps
  its contract in memory"), seen failing against the store in memory
- [x] 1.2 D-1, D-2: `connectors.Connector.SigningIn`, `Store.SetSigningIn`, the store in memory
- [x] 1.3 `internal/migrations/0005_connectors_signing_in.sql` and `internal/connectors/postgres` (scenario
  "Pipeline: The store of connectors keeps its contract on Postgres", `test/integration`)

## 2. The write precedes the link

- [x] 2.1 Test "Pipeline: A wait whose ready fails ends with its error", then D-3 in `connectors.Return`,
  `internal/connectors/hub` and the return in memory
- [x] 2.2 Tests "Pipeline: A sign-in that began is kept when its link is given" and "Pipeline: A store that cannot
  keep that a sign-in began gives no link", then D-3 in `signin.go`

## 3. One write of the outcome

- [x] 3.1 Tests "Pipeline: A sign-in that connected the server is ended with its tools", "Pipeline: A sign-in that
  failed after its link is ended alone" and "Pipeline: A sign-in again is kept on the connected connector", then D-4
  and D-8
- [x] 3.2 Test "Pipeline: A sign-in that succeeded as the core stopped is kept and told", then D-7

## 4. One rule at the start

- [x] 4.1 Test "Pipeline: A sign-in left begun is ended and told when the core starts", then D-5: `Manager.Start`
  and its call in `cmd/duq`
- [x] 4.2 Tests "Pipeline: The core's stop leaves a sign-in begun and tells nothing" and "Pipeline: A sign-in the
  core's stop ends before its link gives no notice", then D-6 and D-11; the test of the notice at the stop goes

## 5. A new connector is written after the answer

- [x] 5.1 Tests "Pipeline: A new server that fails was never kept" and "Pipeline: A new server is kept after it
  answered", then D-9 and D-10
- [x] 5.2 Tests "Pipeline: A store that fails before a sign-in's link is the request's error" and "Pipeline: A store
  that fails while a failed connection is undone is the request's error" as the delta words them

## 6. Checks

- [x] 6.1 `AGENTS.md`: the rows of `internal/connectors/manager` and `internal/connectors/postgres`
- [x] 6.2 `go build ./...`, the linter, `go test -short -race -count=1 ./...`, `go test -race -count=1
  ./test/integration/...`, `govulncheck`, `openspec validate --all --strict`
- [ ] 6.3 The jobs `check` and `analysis` of the pull request are green, and the merge queue merges it

## 7. Production

- [ ] 7.1 Deploy: the job `release` is green, and `GET /health` reports the commit
- [ ] 7.2 `Duq tells its owner that a restart ended a sign-in`
- [ ] 7.3 `Duq tells its owner that a kill ended a sign-in`
- [ ] 7.4 `A connection survives a restart`
- [ ] 7.5 `The owner connects, uses and removes a server after the faults are closed`
- [ ] 7.6 Archive the change: `openspec-archive-change`, after `sign-in-return` and `audit-faults`
