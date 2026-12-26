## Architecture

1. **Uniform input metadata (`internal/agent/events.go`):** `kinds` (`map[kind]kindSpec`) is the single source of truth for `ownerSpoke`, `closesApprovals`, `preparesApproval`, `coreCommand`, `autonomous`, and `carriesOwnerLang`.
2. **Default-channel thinking stream (`internal/agent/live.go`, `internal/agent/turns.go`):** No `Lazy Output Gate` or special-case suppression: autonomous turns target `place.channel` (currently `telegram`) and use the standard `drafter` (`<tg-thinking>` + `visible(..., true)`).
3. **Keep-turns hygiene (`internal/agent/context.go`):** `trimKeptTurns` walks `turns` backward counting non-silent turns until `keep` is reached, slicing `turns[:i]` so monotonic `seq` cutoffs (`compact()` `c.turn == d.Through`) remain preserved and fallback compaction still works if silent turns exceed one request.
4. **Startup version signal & persona (`internal/agent/version.md`, `internal/persona/agent.md`):** `version.md` emits `[startup: version %s]\n\n%s` and `persona/agent.md` defines `[startup: version <v>]` and `[trigger "<name>" (id: <id>)]` under `# Protocol`, staying within `persona.MaxAgentBytes` (`3600` bytes).
