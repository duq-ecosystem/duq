# journal-read Specification

## Purpose

Provide a read-only `journal` tool so the model can list past turns (with pagination, timestamp, and failure filters) and inspect individual turns to diagnose what happened and why.

## Requirements

### Requirement: The journal tool lists and inspects past turns
`internal/agent` SHALL provide `NewLookback(records journal.Records, limits LookbackLimits) (tools.Tool, error)` returning a read-only `"main"`-only tool `journal` validating `turn` (>= 1, exclusive of other arguments), `before` (>= 1), `until` (RFC 3339), `failed` (bool), and optional `session` (string), and reporting `session` on listed summaries.

#### Scenario: Pipeline: Recent turns are listed newest first with pagination
- **GIVEN** a journal holding more than `DUQ_JOURNAL_TURNS` turns
- **WHEN** `journal` is called with `{}` and then with `{"before": <oldest returned>}`
- **THEN** the first call returns `DUQ_JOURNAL_TURNS` turns newest first with `"more": true`, and the second returns the remaining older turns with `"more": false`

#### Scenario: Pipeline: Turns are filtered by timestamp
- **GIVEN** a journal holding turns recorded at different UTC timestamps
- **WHEN** `journal` is called with `{"until": "<RFC3339>"}`
- **THEN** only turns recorded at or before that timestamp are returned, newest first

#### Scenario: Pipeline: Turns are filtered by session
- **GIVEN** a journal holding turns in `"main"` and `"group:telegram:-1001"`
- **WHEN** `journal` is called with `{"session": "group:telegram:-1001"}`
- **THEN** only turns recorded in `"group:telegram:-1001"` are returned, newest first, with `"session": "group:telegram:-1001"` on each summary

#### Scenario: Pipeline: Failed turns are filtered across pages
- **GIVEN** a journal with many successful turns and older turns carrying failures
- **WHEN** `journal` is called with `{"failed": true}`
- **THEN** it pages through `records.Turns` in Go until `DUQ_JOURNAL_TURNS` failed turns are found or the journal begins, returning only turns with at least one failure

#### Scenario: Pipeline: Every failure kind is recognised by failureOf
- **GIVEN** events of types `send.failed`, `answer.undelivered`, `fault.noted`, `turn.finished` with error, `approval.decided` with `unshown`, `tool.executed` with `is_error`, `model.replied` with an `is_error` part, and `engine.awaited`
- **WHEN** `failureOf` inspects each event
- **THEN** each returns a non-empty failure description, and non-failure events return empty

#### Scenario: Pipeline: Summary fields are cut at 200 runes
- **GIVEN** a turn whose input, answer, and failure each exceed 200 runes (including multibyte UTF-8 characters)
- **WHEN** `journal` lists that turn
- **THEN** `input`, `answer`, and each failure entry are cut at 200 runes followed by `…`

#### Scenario: Pipeline: Turn outcomes match turn state
- **GIVEN** turns that are open, answered, silent (`answer.withheld`), command-done, send-failed, and failed
- **WHEN** `journal` lists them
- **THEN** their `outcome` values are `open`, `answered`, `silent`, `done`, `send failed`, and `failed` respectively

#### Scenario: Pipeline: Single turn inspection returns all events stripped of private fields
- **GIVEN** a turn with events whose `data` holds top-level `address`, `user`, and `session`
- **WHEN** `journal` is called with `{"turn": <seq>}`
- **THEN** it returns `{"turn": <seq>, "events": [...]}` in ascending `seq` order with `address`, `user`, and `session` removed from each event's top-level `data`

#### Scenario: Pipeline: Long strings in single-turn events are cut at the text limit
- **GIVEN** a turn holding a nested string longer than `DUQ_JOURNAL_TEXT_LIMIT` runes
- **WHEN** `journal` is called with `{"turn": <seq>}`
- **THEN** that string is cut to `DUQ_JOURNAL_TEXT_LIMIT` runes followed by `… (cut: <n> characters)`

#### Scenario: Pipeline: Oversized results are cut at a whole rune within the result limit
- **GIVEN** a journal call whose JSON output exceeds `DUQ_JOURNAL_RESULT_LIMIT` bytes with multibyte UTF-8 at the limit
- **WHEN** `journal` returns the result
- **THEN** the content is cut at a whole UTF-8 rune boundary at or before `DUQ_JOURNAL_RESULT_LIMIT` bytes followed by `… (cut: the result was <n> bytes)`

#### Scenario: Pipeline: Unknown turn or non-turn seq returns an error result
- **GIVEN** a journal holding turn 1 with child event seq 2
- **WHEN** `journal` is called with `{"turn": 999}` and with `{"turn": 2}`
- **THEN** each returns an error result `There is no turn <n>.`

#### Scenario: Pipeline: Invalid or conflicting arguments return an error result
- **GIVEN** the `journal` tool
- **WHEN** called with `{"turn": 1, "failed": true}`, `{"turn": 0}`, `{"before": 0}`, `{"until": "not-a-time"}`, or invalid JSON
- **THEN** each returns an error result without calling `records.Turns`

#### Scenario: Pipeline: Events containing null-byte escapes round-trip through Turns
- **GIVEN** a journal in memory and in Postgres holding a turn whose event `data` contains `\u0000`
- **WHEN** `Turns` reads that turn
- **THEN** the event's `data` round-trips intact

#### Scenario: Duq looks back at its own journal in chat
- **GIVEN** the production installation after earlier turns
- **WHEN** the owner asks Duq what happened in an earlier turn
- **THEN** Duq calls `journal` without an approval card and answers from the recorded events
