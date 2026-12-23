## 1. The store keeps that a sign-in began

- [x] 1.1 `connectorstest.Contract`: the cases of `The port connectors.Store` and `The port connectors.ToolStore`
  (scenarios "Pipeline: The store of connectors keeps its contract in memory", "Pipeline: The store of tools keeps
  its contract in memory"), seen failing against the store in memory
- [x] 1.2 D-1, D-2: `connectors.Connector.SignIn`, `Store.SetSignIn`, the store in memory
- [x] 1.3 `internal/migrations/0005_connectors_sign_in.sql` and `internal/connectors/postgres` (scenario
  "Pipeline: The store of connectors keeps its contract on Postgres", `test/integration`)

## 2. The write precedes the link

- [x] 2.1 Tests "Pipeline: A sign-in that began is kept when its link is given" and "Pipeline: A store that cannot
  keep that a sign-in began gives no link", then D-3 in `signin.go`
- [x] 2.2 Test "Pipeline: A second request gets the same link" passes on the link of the row

## 3. One write of the outcome

- [x] 3.1 Tests "Pipeline: A sign-in that connected the server is ended with its tools", "Pipeline: A sign-in that
  failed after its link is ended alone" and "Pipeline: A sign-in again is kept on the connected connector", then D-3
  and D-10
- [x] 3.2 Test "Pipeline: A sign-in that succeeded as the core stopped is kept and told", with D-7

## 4. One rule at the start

- [x] 4.1 Test "Pipeline: A sign-in left begun is ended and told when the core starts", then D-4: `Manager.Start`
  and its call in `cmd/duq`
- [x] 4.2 Tests "Pipeline: The core's stop leaves a sign-in begun and tells nothing" and "Pipeline: A sign-in the
  core's stop ends before its link gives no notice", then D-5 and D-6; the test of the notice at the stop goes

## 5. A new connector is written after the answer

- [x] 5.1 Tests "Pipeline: A new server that fails was never kept" and "Pipeline: A new server is kept after it
  answered", then D-8 and D-9
- [x] 5.2 Tests "Pipeline: A store that fails before a sign-in's link is the request's error" and "Pipeline: A store
  that fails while a failed connection is undone is the request's error" as the delta words them

## 6. Checks

- [x] 6.1 `AGENTS.md`: the rows of `internal/connectors/manager` and `internal/connectors/postgres`
- [x] 6.2 `go build ./...`, the linter, `go test -short -race -count=1 ./...`, `go test -race -count=1
  ./test/integration/...`, `govulncheck`, `openspec validate --all --strict`
- [x] 6.3 The jobs `check` and `analysis` of the pull request are green, and the merge queue merges it

## 7. Production

- [x] 7.1 Deploy: the job `release` is green, and `GET /health` reports the commit
- [x] 7.2 `Duq tells its owner that a restart ended a sign-in`
- [x] 7.3 `Duq tells its owner that a kill ended a sign-in`
- [x] 7.4 `A connection survives a restart`
- [x] 7.5 Of `The owner connects, uses and removes a server after the faults are closed`: the connection with
  its sign-in, the tool's answer after the card, the removal
- [x] 7.5.1 Of 7.5: the same scenario: `/connectors` named `com.notion/mcp`, waiting for its sign-in, before the
  removal, and no longer after it: seen on production on 23.12
- [ ] 7.6 Archive the change: `openspec-archive-change`, after `sign-in-return` and `audit-faults`
