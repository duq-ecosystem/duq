Each task of sections 1 to 4 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail
for the reason expected, then only the code that passes it and every earlier test is written. A scenario marked
"regression" may pass on its first run.

## 1. The identity in the ports

- [x] 1.1 `Pipeline: The store of connectors keeps its contract in memory`, the cases of the identity and of the
  list with the tools: the suite does not compile (`Add` returns one value, `Remove` and `SetSignIn` take a name);
  D-1, D-5: `Connector.ID`, `connectors.Listed`, the port `connectors.Store`, the store in memory
- [x] 1.2 `Pipeline: The store of tools keeps its contract in memory`, the cases of a removed connector whose name
  is kept again: the suite does not compile; D-1: the port `connectors.ToolStore`
- [x] 1.3 `Pipeline: A renewal with no grant kept is not found`: the test does not compile (no
  `connectors.ErrSignedOut`); D-6: the port, the double, the manager's grants, `call`
- [x] 1.4 `Pipeline: The store of connectors keeps its contract on Postgres`: the suite fails (no column `id`);
  D-1, D-5: the column `id` and the statements of the adapter
- [x] 1.5 `Pipeline: The secrets of the connectors kept before are sealed under their identities`: the test does not
  compile (`migrations.Up` takes no resealing); D-3: `Sealer.Reseal`, the migration 6 of Go, `openPostgres`

## 2. The manager writes for the connector it read

- [x] 2.1 `Pipeline: A key given while its connector is removed is no key of the next`: the test fails (the next
  connector of the name is connected with the key, and then: a secret is written); D-2: the secrets are named by the
  identity, and written in the one place, for a connector that is kept
- [x] 2.2 `Pipeline: A key given while its connector is replaced reaches no server of the other`; regression after
  2.1, the test of F7
- [x] 2.3 `Pipeline: A connection that ends after another address took its name connects nothing`: the test fails
  (both answer `is connected`); D-4: `keep` reads what `Add` returns, the flag `kept` goes
- [x] 2.4 `Pipeline: Two connections of one address both connect it`; regression
- [x] 2.5 `Pipeline: A refresh that ends after its connector was replaced leaves the other as it is`: the test
  fails (the other holds the tools of the first server); D-1, D-4
- [x] 2.6 `Pipeline: A call whose connector was replaced carries no key of the other`: the test fails (the first
  server is called with the key of the second); D-2
- [x] 2.7 The one function that answers for a connector that is gone; `unlessRemoved` has no call left and is
  deleted. `Pipeline: A connector removed during its refresh is told as not connected`,
  `Pipeline: A connector removed during its connection is told as not connected`,
  `Pipeline: A connector removed before its tools are set is told as not connected`,
  `Pipeline: A connector removed twice at once is removed` and
  `Pipeline: A sign-in removed before a call renews it is the call's failure` stay green

## 3. The list

- [x] 3.1 `Pipeline: The connectors and their tools are listed by one read`: the test fails (the store is asked for
  the tools of each connector); D-5: `Manager.tools` goes. The test of
  `Pipeline: A connector removed while the lists are read is left out` goes with the reads it held

## 4. The sign-in

- [x] 4.1 `Pipeline: A sign-in that ends after its connector was replaced keeps nothing`: the test fails (the other
  connector holds the grant and the tools, and then: a secret is written); D-2, D-7
- [x] 4.2 `Pipeline: A sign-in whose name another address took gives no link`: the test fails (the link is kept on
  the other connector); D-7
- [x] 4.3 `Pipeline: A sign-in whose connector was removed before its link answers its request`; regression
- [x] 4.4 `Pipeline: A finished sign-in is one secret under the connector's name` and
  `Pipeline: A store that fails before a sign-in's link is the request's error`, as the delta words them, and every
  other scenario of `connector-sign-in` stay green

## 5. Checks

- [x] 5.1 The comments of `catalogue.resolve` and `catalogue.free` say what they do (D-8); `AGENTS.md`: the rows of
  `internal/connectors`, `internal/connectors/postgres` and `internal/secrets`
- [x] 5.2 `go build ./...`, the linter, `go test -short -race -count=1 ./...`,
  `go test -race -count=1 ./test/integration/...`, `govulncheck`, `openspec validate --all --strict`
- [x] 5.3 The description of the pull request gives, for `internal/connectors`, `internal/connectors/manager`,
  `internal/connectors/postgres` and `internal/connectors/connectorstest`, the lines of working code and the
  linter's findings before and after
- [x] 5.4 The checks of the pull request are green, and it is merged by rebase

## 6. Production

- [x] 6.2 Deploy: the job `release` is green, and `GET /health` reports the commit
- [x] 6.4 `A server is connected, used and removed after the connectors were identified`: seen on production on 23.12,
  version 0.3.5.4, with the server `ai.bowmark/bowmark`, which asks for a key and takes any word
- [x] 6.5 `A connection survives a restart`
- [ ] 6.6 Archive the change: `openspec-archive-change`, after `signin-kept`, `sign-in-return`, `audit-faults`,
  `connector-error-kinds` and `commands-apart`

The tasks 6.1 and 6.3 are removed, for they cannot be done: the change is deployed, and the migration 7 of
`tools-live-in-memory` dropped every connector and its secrets, so production holds no connector kept before.
