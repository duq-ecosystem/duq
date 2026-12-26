## 1. Schema, `internal/triggers` port, and cron evaluator

- [x] 1.1 Add `internal/migrations/0020_triggers.sql` (`triggers` table and partial index `triggers_due_idx`) and update expected table list in `test/integration/migrations_test.go`
- [x] 1.2 Implement `internal/triggers` (`triggers.go`, `cron.go`) with 5-method `Store` interface, `ValidateAndPrepare`, misfire-coalescing `Advance`, `MatchesEvent`, and 5-field POSIX `NextCron` with embedded `time/tzdata`, covered by unit tests (`triggers_test.go`, `cron_test.go`)

## 2. Test double, Postgres adapter, and import boundaries

- [x] 2.1 Implement thread-safe `internal/triggers/triggerstest` (`memory.go`, `contract.go`, `memory_test.go`) and `internal/triggers/postgres` (`postgres.go`) plus `test/integration/triggers_test.go`
- [x] 2.2 Configure strict `depguard` rules (`triggers`, `triggers-double`, `triggers-postgres`, `triggers-runner`, `only-triggers-*`, `unnamed`, `only-toolschema`, `duq`) in `.golangci.yaml`

## 3. Event-driven runner, core tools, agent `kindTrigger`, and composition root

- [x] 3.1 Implement `internal/triggers/runner` (`runner.go`, `tools.go`, `runner_test.go` with `testing/synctest`) using `context.WithDeadline` without polling, `OnSignal` event matching/coalescing/fallback, and core tools `trigger_create`, `trigger_list`, `trigger_update`, `trigger_delete`
- [x] 3.2 Add `kindTrigger` and `Agent.Trigger` to `internal/agent` (`events.go`, `context.go`, `turns.go`, `trigger.go`, `trigger_test.go`) with `said.Theirs` framing for external event payloads, and wire `triggers` into `cmd/duq` (`main.go`, `outside.go`, `core.go`, `core_test.go`, `main_test.go`)

## Production verification

- [ ] Verify PR CI completes under three minutes with all checks green, merges to `master`, deploys to production, and verifies both a scheduled time trigger and an MCP connector event trigger end-to-end in Telegram before archiving `triggers`
