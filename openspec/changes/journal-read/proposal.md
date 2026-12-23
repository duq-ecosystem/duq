# Proposal: journal-read

## Why

The journal (`events`) is the single source of truth of Duq's conversation (`A-6`). Every turn, failure, approval,
tool call, and model reply is recorded there, yet Duq itself can only see what fits in its current context window (and
after compaction, only a summary). When the owner asks what happened earlier, why a turn or delivery failed, or what
was said before compaction, Duq has no way to inspect its own journal.

## What Changes

- Add a read-only second interface `journal.Records` to `internal/journal` (keeping `journal.Journal` unchanged, `A-4`)
  with `Turns(ctx, Query) ([]Turn, error)`, returning turns newest first with each event's timestamp (`Recorded`).
- Add migration `0010_events_turn_index.sql` creating `CREATE INDEX events_turn ON events (turn);`.
- Implement `journal.Records` in `internal/journal/postgres` and `internal/journal/journaltest`, and extend the
  journal contract suite with `Turns` scenarios.
- Add the read-only `journal` tool in `internal/agent/lookback.go` (`NewLookback`), offered directly to the model
  (not behind `tool_search`) before the approval gate:
  - Lists recent turns newest first (`{"turns":[...],"more":bool}`) with `before`, `until`, and `failed` filters.
  - Reads a single turn whole (`turn: <seq>`), stripping top-level `address`, `user`, `session` from event `data`,
    truncating long strings at `DUQ_JOURNAL_TEXT_LIMIT` runes, and capping total output at `DUQ_JOURNAL_RESULT_LIMIT`
    bytes.
  - Classifies turn failures via `failureOf(event)` beside `events.go`.
- Add configuration variables `DUQ_JOURNAL_TURNS=10`, `DUQ_JOURNAL_TEXT_LIMIT=2000`, and
  `DUQ_JOURNAL_RESULT_LIMIT=32768` (positive integers, no defaults in code) in `deploy/.env.example`,
  `deploy/compose.yaml`, and `cmd/duq`.
- Allow `internal/agent` to import `internal/toolschema` in `docs/architecture.md` (`A-2`) and `.golangci.yaml`.

## What Is Stored

- No new table and no new column.
- One new index on `events`: `CREATE INDEX events_turn ON events (turn);`.

## What Is Deliberately Absent

- No SQL written by the model, no writing tool, no second store or text index, and no semantic search (`A-20`).
- No second decoder of journal events outside `internal/agent`.
