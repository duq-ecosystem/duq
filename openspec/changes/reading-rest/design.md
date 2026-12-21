## Decisions

Findings of `full-scan-2026-12-21/result2.md`, `result8.md` and `result9.md` in the process directory; the executor
reads each finding and the place whole, and stops and reports when a place is not as described. It starts after
the changes `reading-1`, `agent-runner`, `install-app` and `dead-weight` are on `master`, and touches nothing they
changed otherwise than a finding says.

- **D-1** (result9 n.10) `models.Table.Check(adapters []string) error`, called by the composition root at the
  start; its test gives tables of the test. The test that parsed `models.json` by hand is deleted.
- **D-2** (result8 F-10, F-11; result9 n.21, n.22) The contract suites: the scenarios are closures of a table
  inside `Contract`, with no `t.Helper()` in a scenario's body; no suite names an adapter (`telegram`, `slack`,
  `native`, `claude`): neutral names; `expect` and `assertRising` are inline; the tools' contract requires
  `tools.UnknownTool(name)` and no error for a tool not offered, and every provider keeps it.
- **D-3** (result9 n.7) `TestSince` and `TestSinceWithoutTheNotesOfTheCurrentVersion` are named for what they show.
- **D-4** (result2 n.8, n.9, n.11-13, n.15, n.16) `cmd/duq`: every command is one row of one table with the
  signature `func(ctx, args) error`; the interrupted run that was shown is a field of the coded error, not a second
  value told apart by its address; the opening of the database and of the store of secrets lies in a file named
  for it, and gives a `secrets.Store` so that no seam names the adapter of Postgres; `duq pair --status` opens the
  database without applying the migrations; the table of `outside_test.go` gains the mapped IPv4 address, the
  link-local and the multicast.
- **D-5** (result2 n.2-7) `cmd/duq/main_test.go`: the tests "a variable is absent or wrong → it is named" are one
  table over every variable, with the scenario's name as the subtest's; no assertion helper; names say the
  outcome; the channel's variables come from the channel adapter's declaration, not from the name of an adapter;
  `closedOutside` fails by a message for every seam.
- **D-6** (result9 n.13, n.19, n.20, n.14) `test/integration`: the test of the store with the manager is named for
  what it shows (a tool Postgres cannot keep is left out); the core's tests name no adapter's CLI and say their
  outcome; `assertOneLineError` returns the line and the test asserts. `test/compose/install_test.go` names no
  adapter and has no assertion helper; the screen reader it shares with `internal/install/screen` lies once in a
  test package beside `screen`.
- **D-7** (result2 n.18-22) `deploy/.env.example` is the consistent configuration of one engine;
  `DUQ_ENGINE_RUNTIME` needs no value for an engine without a runtime and the installer's `/dev/null` goes, if the
  real Compose accepts the empty source of a service outside the active profiles (the executor tries it on the
  real Compose and reports; if not, it stays with the reason); each port of the stack is written once in
  `compose.yaml`; the service `edge` has a health check and a network of its own with the core.
- **D-8** (result2 n.23-26, n.28) `A-3` keeps the principle and names `.golangci.yaml` as the one list; `A-18`
  names long polling of an outside API as its exception; the table of processes says why `P-3` is absent; the
  `replace` of `go.mod` has a comment that says what the fork mends and when it goes.
- **D-9** (result9 n.23, n.25) `tools.Tool.Card` returns the refusal as its own result, not as a card told apart
  by a nil of another result. The columns `headers` and `input_schema` get a comment that says why they are `json`.
