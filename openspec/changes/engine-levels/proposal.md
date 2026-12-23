## Why

Duq's `internal/models/models.json` already defines three model levels (`default`, `cheap`, and `strong`) for every engine adapter (`native`, `antigravity`, `claude`), yet `cmd/duq` only builds and calls `default`. Upcoming capabilities such as live voice (`talker` on `cheap` running concurrently with `agent` on `default`), lightweight summarization, or deep reasoning need to run multiple model levels of the currently configured engine concurrently behind the `engine.Engine` port without per-feature engine plumbing or manual model selection by the owner.

## What Changes

- Generalize engine construction in `cmd/duq` and `duq engine` (`P-5`) to instantiate `map[models.Level]engine.Engine` and `map[models.Level]func(engine.Request) bool` for all three levels (`default`, `cheap`, `strong`) of `DUQ_ENGINE`.
- Add `Slot string` to `internal/engine/adapter.Config` so runtime adapters (`antigravity`, `claude`) isolate per-slot agent/MCP config files inside `DUQ_ENGINE_DIR` and support concurrent calls across distinct levels without file races.
- Add `string level = 6;` to `duq.engine.v2.RunStart` (`proto/duq/engine/v2/engine.proto`) and serve per-level serialization in `internal/engine/remote` (`NewLevelsServer`, `NewLevelClient`), preserving the port invariant that no single `engine.Engine` instance executes two steps at once while allowing `default`, `cheap`, and `strong` to run in parallel.
- Update architecture rule `A-22` so the core uses `default` for primary turns and may invoke `cheap` or `strong` concurrently for internal capabilities without exposing separate model settings to the owner.

## What is stored

- No new database tables, migrations, or secrets. All three levels reuse the single credential of `DUQ_ENGINE` (`secrets.Engine(adapter)` or the runtime directory).

## What is deliberately absent

- Owner-facing per-level model configuration or separate `/talker` model selection.
- Mixing two different engine adapters at the same time (e.g. `native` for `cheap` while `DUQ_ENGINE=antigravity`).

## Capabilities

### New Capabilities

- `engine-levels`: concurrent multi-level engine instances (`default`, `cheap`, `strong`) behind the `engine.Engine` port.

### Modified Capabilities

- `architecture`: rule `A-22` allows concurrent calls on `default`, `cheap`, and `strong` of the active engine.
- `engine-isolation`: `duq.engine.v2.EngineService` routes each `Run` call by `RunStart.level` with per-level serialization.
- `engine-claude`: isolates per-slot MCP config files (`mcp-<slot>.json`) and supports concurrent level calls.

## Impact

- `proto/duq/engine/v2/engine.proto`, `internal/gen/duq/engine/v2`.
- `internal/engine/adapter`, `internal/engine/remote`, `internal/engine/antigravity`, `internal/engine/claude`.
- `cmd/duq/core.go`, `cmd/duq/engine.go`.
- `docs/architecture.md`, `docs/capabilities.md`, `AGENTS.md`.
