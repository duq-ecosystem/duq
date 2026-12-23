## Context

`internal/models/models.json` already specifies `default`, `cheap`, and `strong` models per engine adapter (`native`, `antigravity`, `claude`), but `cmd/duq/engine.go` only reads `table.Levels[models.Default][e.name]`. Furthermore, `internal/engine/remote/server.go` holds a single `running chan struct{}` semaphore across the whole `Server`, serializing all `EngineService.Run` calls, and `antigravity`/`claude` write fixed filenames (`duq.md`, `mcp.json`) inside `DUQ_ENGINE_DIR`.

## Goals / Non-Goals

**Goals:**
- Allow `default`, `cheap`, and `strong` of the active `DUQ_ENGINE` to execute concurrently without touching `internal/engine`'s single-call-per-Engine invariant (`engine.Engine`).
- Eliminate file-overwrite races in `duq engine` when two slots run concurrently.
- Zero breaking changes to existing `engine.v2` callers (`RunStart.level == ""` defaults to `default`; `remote.NewServer(e)` wraps `NewLevelsServer`).

**Non-Goals:**
- Running two different vendors (e.g. `native` + `antigravity`) simultaneously.
- User-facing configuration of individual slot models.

## Decisions

### D-1. Protobuf Extension (`proto/duq/engine/v2/engine.proto`)

Add `string level = 6;` to `message RunStart`. Backward compatible under `buf breaking`: empty string resolves to `models.Default` (`"default"`).

### D-2. Per-Slot Isolation in `internal/engine/adapter`, `antigravity`, and `claude`

- `adapter.Config` gains `Slot string` (`""` for `default`, `"cheap"`, `"strong"`).
- `internal/engine/antigravity`:
  - `agentName(slot)` returns `"duq"` when `slot == ""` and `"duq-" + slot` otherwise.
  - `.gemini/config/agents/<agentName>.md` and `--agent <agentName>` are therefore isolated per slot.
  - `settings.json` is identical across slots and written atomically via `atomicfile.Write`.
  - Each `Engine` instance (`process.NewKept`) owns its own `agy acp` child process and loopback `mcpbridge`, eliminating OAuth/session contention between slots.
- `internal/engine/claude`:
  - `mcpConfigPath(cfg)` returns `filepath.Join(cliDir(cfg), "mcp.json")` when `cfg.Slot == ""` and `filepath.Join(cliDir(cfg), "mcp-"+cfg.Slot+".json")` otherwise.

### D-3. `internal/engine/remote` (`server.go`, `client.go`)

- `NewLevelsServer(engines map[models.Level]engine.Engine) *Server` keeps `slots map[models.Level]*slotState`, each with its own `engine engine.Engine` and `running chan struct{}` (capacity 1).
- `NewServer(e engine.Engine) *Server` delegates to `NewLevelsServer(map[models.Level]engine.Engine{models.Default: e})` so all existing tests stay valid.
- `NewLevelClient(conn *grpc.ClientConn, level models.Level) *Client` sets `RunStart.Level = string(level)`. `NewClient(conn)` delegates to `NewLevelClient(conn, models.Default)`.

### D-4. `cmd/duq` Wiring (`engine.go`, `core.go`)

- `setup` exposes:
  - `engines map[models.Level]func(secrets.Store) (engine.Engine, error)`
  - `fits map[models.Level]func(engine.Request) bool`
- `serveEngine` builds all three `engine.Engine` instances (`Default`, `Cheap`, `Strong`) sharing `cfg.Credentials` and serves them via `remote.NewLevelsServer`.

## Risks / Trade-offs

- **Three child processes in `P-5`:** `default`, `cheap`, and `strong` start lazily on first `Step` (`process.Kept`), so unused levels consume 0 RAM.
