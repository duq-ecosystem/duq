# Tasks: journal-read

- [x] Author OpenSpec change `journal-read` and deltas for `foundation`, `telegram-text-turn`, `architecture`.
- [x] Add `journal-read` to `docs/capabilities.md`, update `docs/architecture.md` (`A-2`), `AGENTS.md`, and `.golangci.yaml`.
- [x] Add `journal.Records` port types and interface in `internal/journal/journal.go`.
- [x] Add migration `internal/migrations/0010_events_turn_index.sql`.
- [x] Implement `Turns` in `internal/journal/postgres` and `internal/journal/journaltest`, and add `Turns` contract tests.
- [x] Add `toolschema.AtLeast` helper in `internal/toolschema/toolschema.go`.
- [x] Implement `NewLookback` and `failureOf` in `internal/agent/lookback.go` with unit tests for all 12 pipeline scenarios and the failure table.
- [x] Wire `DUQ_JOURNAL_TURNS`, `DUQ_JOURNAL_TEXT_LIMIT`, `DUQ_JOURNAL_RESULT_LIMIT` and `journal` tool in `deploy/.env.example`, `deploy/compose.yaml`, `cmd/duq/core.go`, `cmd/duq/outside.go`, and tests.
- [x] Run unit tests, Postgres integration tests, linter, OpenSpec strict validation, and coverage check; open PR and wait for CI.

## Production verification

- [ ] Duq looks back at its own journal in chat
