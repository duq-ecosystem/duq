## MODIFIED Requirements

### Requirement: One-shot and recurring time triggers
Duq SHALL support persistent `at`, `every` (`>= 1s`), and `cron` (IANA `timezone`) triggers with optional target `(channel, address)`. Firing a trigger SHALL run `kind: "trigger"` directly in the persistent session of its target chat or topic (`"main"` when unset), disable `at`/`once` triggers, and coalesce missed runs without drift; group triggers SHALL expose external connector and chat tools while omitting host admin and private journal tools.

#### Scenario: A one-shot trigger fires at its time and disables itself
- **GIVEN** the production installation
- **WHEN** the owner asks Duq to send a reminder in one minute
- **THEN** Duq creates an `at` trigger, delivers the reminder at that minute in the default channel, and leaves the trigger disabled (`enabled = false`, `next_run_at` null) in `triggers`

#### Scenario: Pipeline: A one-shot trigger fires at its deadline and disables itself
- **GIVEN** a running trigger runner with an enabled `at` trigger scheduled 10 seconds in the future
- **WHEN** virtual time advances by 10 seconds
- **THEN** the runner fires the trigger once with origin `trigger:<id>:<due_unix>` and disables it so later time advances do not fire it again

#### Scenario: Pipeline: A recurring interval trigger advances on cadence and coalesces missed runs
- **GIVEN** an enabled `every` trigger with schedule `10m` whose `next_run_at` was 35 minutes ago during downtime
- **WHEN** `Advance` computes the next schedule at `now`
- **THEN** `next_run_at` advances to 5 minutes after `now` (4 steps of `10m` from the anchor) and the runner fires once for the missed interval

#### Scenario: Pipeline: A cron trigger computes next occurrence in its IANA timezone across DST
- **GIVEN** a `cron` trigger in `America/New_York` or `Europe/Moscow` across normal days and a spring-forward DST gap
- **WHEN** `NextCron` computes the next firing timestamp
- **THEN** it returns the exact UTC instant strictly after `now` without duplicating or stalling on nonexistent local minutes

#### Scenario: Pipeline: A topic-bound trigger runs inside the topic session with external tools and supports in-topic follow-ups
- **GIVEN** an allowlisted group forum topic `-1001/topic/77` titled `"Club / Crypto Digest"` and an external MCP connector tool alongside owner-only `bash` and `journal` tools
- **WHEN** the owner creates a trigger targeting `"Crypto Digest"`, the trigger fires and fetches data via the external connector tool to post a digest, and a member replies in `-1001/topic/77` asking a follow-up question about that digest
- **THEN** `trigger_create` resolves `"Crypto Digest"` to `("telegram", "-1001/topic/77")`, the trigger turn runs directly in `"group:telegram:-1001/topic/77"` seeing the external connector tool and `ChatTools` without `bash` or `journal`, delivers the digest to `-1001/topic/77` without streaming a draft, and the follow-up turn in `"group:telegram:-1001/topic/77"` sees the full digest turn in its own session context

### Requirement: Core tools manage triggers without approval gates
`internal/triggers/runner` SHALL provide four `Consequences: false` tools (`trigger_create`, `trigger_list`, `trigger_update`, `trigger_delete`) validated via `internal/toolschema`, with optional `channel` and `address` (defaulting to the active non-default topic or resolving allowlisted chats by address or title). `trigger_create` SHALL reject non-future `at` times, mutations SHALL wake the runner, and `Consequences: true` calls still require approval (`A-12`).

#### Scenario: Pipeline: Core trigger tools create list update and delete triggers without approval
- **GIVEN** the core tools returned by `Runner.Tools()`
- **WHEN** `trigger_create`, `trigger_list`, `trigger_update`, and `trigger_delete` are called (including target `address` creation and update)
- **THEN** every tool declares `Consequences == false`, rejects invalid schedules, unallowlisted target chats, or past `at` timestamps as tool error results, persists valid changes including `channel` and `address`, wakes the runner, and deletes existing triggers cleanly

### Requirement: What triggers stores
The capability SHALL persist triggers in the Postgres table `triggers` (`0020_triggers.sql` and `0024_topic_sessions.sql`) with columns `id`, `name`, `prompt`, `kind`, `schedule`, `timezone`, `connector`, `uri`, `match_text`, `window_seconds`, `once`, `enabled`, `channel`, `address`, `next_run_at`, `last_run_at`, and `created_at`, plus partial index `triggers_due_idx`. No secret and no `.env.example` variable is added.

#### Scenario: Pipeline: The store of triggers keeps its contract in memory and on Postgres
- **GIVEN** `triggerstest.Memory` in unit tests and `triggers/postgres.Store` in integration tests
- **WHEN** `triggerstest.Contract` runs against the store
- **THEN** `Create`, `List`, `Update`, `Delete`, and `ClaimDue` satisfy all persistence (including `channel` and `address`), rollback, locking, one-shot disablement, and recurring advancement invariants
