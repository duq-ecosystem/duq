## MODIFIED Requirements

### Requirement: One-shot and recurring time triggers
Duq SHALL support persistent `at`, `every` (`>= 1s`), and `cron` (IANA `timezone`) triggers with optional `(channel, address)`. Owner triggers (default DM or owner DM topics) SHALL run `kind: "trigger"` in an isolated `"trigger:<id>"` session (keeping `"main"` and `"topic:*"` clean, inspectable via `journal`), while group triggers run in `"group:<channel>:<address>"` with `ExternalGate` and `ChatTools`; `at`/`once` disable on fire and missed runs coalesce.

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

#### Scenario: Pipeline: Personal owner triggers run in isolated trigger sessions and are inspectable from main via journal
- **GIVEN** an owner conversation in `"main"` and a personal owner trigger `t-daily` calling an owner tool before delivering a brief summary to the owner's DM
- **WHEN** `t-daily` fires and completes, and the owner then asks in `"main"` where the trigger got its figures
- **THEN** `t-daily` executes in `"trigger:t-daily"` with full owner tools and `[owner language: <tag>]`, delivers only its final message to the owner's DM while adding zero cron prompts or tool calls to `"main"`, and `"main"` inspects `"trigger:t-daily"` via `journal` to answer from the recorded turn
