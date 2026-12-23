# Design: journal-read

## Port `internal/journal`

`journal.Journal` stays two methods (`Append`, `Read`). A second interface `journal.Records` (`A-4`) adds
`Turns(ctx context.Context, q Query) ([]Turn, error)`:

- `Query{Turn, Before int64; Until time.Time; Limit int}`
- `Turn{Events []Recorded}`
- `Recorded{Event; At time.Time}`

In Postgres, `Turns` selects the matching `input.received` root rows (using `events_turn` index for child rows) and
fetches all events where `seq = ANY($roots) OR turn = ANY($roots)` ordered by `seq`, grouping them into turns ordered
newest-first (descending root `seq`), with each turn's events in ascending `seq` order.

- When `q.Turn > 0`, it returns at most that one turn (only if `seq = q.Turn AND turn IS NULL AND type = 'input.received'`).
- Otherwise it returns at most `q.Limit` turns (`<= 0` returns empty) whose root `seq < q.Before` (if `q.Before > 0`)
  and `created_at <= q.Until` (if `!q.Until.IsZero()`).

## Lookback tool (`internal/agent/lookback.go`)

`NewLookback(records journal.Records, limits LookbackLimits) (tools.Tool, error)` returns a non-deferred,
`Consequences: false` tool named `journal`. Its input schema is built and checked via `internal/toolschema`.

- Combining `turn` with any other argument (`before`, `until`, `failed`) returns an error result.
- List mode fetches `limits.Turns + 1` turns (or pages of `limits.Turns` when `failed: true`, filtering in Go until
  `limits.Turns + 1` matching turns are found or the journal begins) to compute `"more"`.
- Each summary entry holds `turn`, `at` (RFC 3339 UTC), `kind`, `input`, `answer`, `outcome` (`open`, `answered`,
  `silent`, `done`, `send failed`, `failed`), and `failures` (omitted when empty). `input`, `answer`, and each failure
  are truncated to 200 runes with `…`.
- Single-turn mode returns `{"turn":<n>,"events":[{"seq":...,"at":"...","type":"...","data":{...}}]}` with top-level
  `address`, `user`, `session` removed from `data` and any JSON string longer than `limits.Text` runes cut with
  `… (cut: <n> characters)`.
- Any result exceeding `limits.Result` bytes is truncated at a whole UTF-8 rune boundary with
  `… (cut: the result was <n> bytes)`.
